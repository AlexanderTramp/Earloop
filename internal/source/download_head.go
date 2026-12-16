package source

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"earloop/internal/study"
)

// Partial is the start of a media download: a file holding the first Size
// bytes, which plays as far as it goes, and what is needed to fetch the rest.
// When the server would not send a part, or the file is no longer than the
// part asked for, Complete is set and Path is the whole file.
type Partial struct {
	Path     string
	Complete bool
	// Size is the bytes in Path and Total those of the whole file.
	Size, Total int64
	// URL is where the rest is, after the redirects the link went through.
	URL string
	// Final is where the whole file is kept once Finish has fetched the rest.
	Final string
}

var contentRange = regexp.MustCompile(`^bytes (\d+)-(\d+)/(\d+)$`)

// headPrefix names the part of a download that is still on its way, so that
// it is never taken for the finished file of an earlier download.
const headPrefix = "head-"

// IsHead reports whether path is the start of a download that was never
// finished (see Partial).
func IsHead(path string) bool { return strings.HasPrefix(filepath.Base(path), headPrefix) }

// DownloadHead saves the first head bytes of a media link, so that work on the
// start of it (such as recognising the first minute of speech) can begin
// before the rest has arrived; Partial.Finish fetches the rest. A link that
// was downloaded before, or a page that stands in for the file, is handled as
// Download does and comes back Complete.
func DownloadHead(ctx context.Context, client *http.Client, rawURL, dir string, head int64, progress func(done, total int64)) (Partial, error) {
	full := func() (Partial, error) {
		path, err := Download(ctx, client, rawURL, dir, progress)
		return Partial{Path: path, Complete: true}, err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return Partial{}, downloadErr(DownloadOpMkdir, err)
	}
	emitDownloadEvent(ctx, DownloadPhaseDirectory, nil)
	name := unsafeName.ReplaceAllString(mediaName(rawURL), "_")
	prefix := study.Digest([]byte(normalizeURL(rawURL)))[:10] + "-"
	if existing, _ := filepath.Glob(filepath.Join(dir, prefix+"*")); len(existing) > 0 {
		return full()
	}
	resp, err := getRange(ctx, client, rawURL, fmt.Sprintf("bytes=0-%d", head-1))
	if err != nil {
		return Partial{}, err
	}
	defer resp.Body.Close()
	if strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "text/html") {
		resp.Body.Close()
		return full()
	}
	final, err := finalPath(dir, prefix, name, resp)
	if err != nil {
		return Partial{}, err
	}
	m := contentRange.FindStringSubmatch(resp.Header.Get("Content-Range"))
	if resp.StatusCode != http.StatusPartialContent || m == nil || m[1] != "0" {
		// The server sent everything, as a plain download would have.
		path, err := saveBody(ctx, resp, final, progress)
		return Partial{Path: path, Complete: true}, err
	}
	total, _ := strconv.ParseInt(m[3], 10, 64)
	if total > maxMediaBytes {
		return Partial{}, errors.New("媒体文件超过 4 GB")
	}
	if total <= head {
		path, err := saveBody(ctx, resp, final, progress)
		return Partial{Path: path, Complete: true}, err
	}
	headPath := filepath.Join(dir, headPrefix+filepath.Base(final))
	resp.ContentLength = total // the bar counts the whole file
	if _, err = saveBody(ctx, resp, headPath, progress); err != nil {
		return Partial{}, err
	}
	info, err := os.Stat(headPath)
	if err != nil {
		return Partial{}, downloadErr(DownloadOpStat, err)
	}
	return Partial{Path: headPath, Size: info.Size(), Total: total, URL: resp.Request.URL.String(), Final: final}, nil
}

// Finish fetches the rest of the file and returns the whole of it, which is
// kept where a plain Download would have kept it. The start in p.Path is left
// for the caller to remove once nothing plays from it.
func (p Partial) Finish(ctx context.Context, client *http.Client, progress func(done, total int64)) (string, error) {
	if p.Complete {
		return p.Path, nil
	}
	resp, err := getRange(ctx, client, p.URL, fmt.Sprintf("bytes=%d-", p.Size))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	m := contentRange.FindStringSubmatch(resp.Header.Get("Content-Range"))
	if resp.StatusCode != http.StatusPartialContent || m == nil || m[1] != strconv.FormatInt(p.Size, 10) {
		return "", errors.New("服务器没有从断点继续发送文件")
	}
	part, err := os.OpenFile(p.Final+".part", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return "", downloadErr(DownloadOpCreate, err)
	}
	defer os.Remove(p.Final + ".part")
	emitDownloadEvent(ctx, DownloadPhaseFile, nil)
	err = copyHead(part, p.Path)
	if err == nil {
		err = copyDownload(part, io.LimitReader(&progressReader{r: resp.Body, done: p.Size, total: p.Total, fn: progress}, maxMediaBytes), DownloadOpReceive, func() {
			emitDownloadEvent(ctx, DownloadPhaseReceive, nil)
		})
	}
	closeErr := part.Close()
	if err == nil && closeErr != nil {
		err = downloadErr(DownloadOpClose, closeErr)
	}
	if err == nil {
		emitDownloadEvent(ctx, DownloadPhaseClose, nil)
		err = ctx.Err()
	}
	if err != nil {
		return "", err
	}
	if info, statErr := os.Stat(p.Final + ".part"); statErr != nil || info.Size() != p.Total {
		return "", errors.New("下载的文件不完整")
	}
	if err := os.Rename(p.Final+".part", p.Final); err != nil {
		return p.Final, downloadErr(DownloadOpRename, err)
	}
	emitDownloadEvent(ctx, DownloadPhaseSaved, nil)
	return p.Final, nil
}

func copyHead(dst io.Writer, path string) error {
	in, err := os.Open(path)
	if err != nil {
		return downloadErr(DownloadOpRead, err)
	}
	defer in.Close()
	return copyDownload(dst, in, DownloadOpRead, nil)
}

// getRange is get with a Range header.
func getRange(ctx context.Context, client *http.Client, rawURL, byteRange string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Earloop/0.1 (+podcast reader)")
	req.Header.Set("Range", byteRange)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		resp.Body.Close()
		return nil, fmt.Errorf("服务器返回 %s：%s", resp.Status, rawURL)
	}
	return resp, nil
}
