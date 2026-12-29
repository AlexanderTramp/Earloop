package source

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"earloop/internal/study"
)

const maxMediaBytes = 4 << 30

var unsafeName = regexp.MustCompile(`[^\p{L}\p{N}._-]+`)

var contentTypeExt = map[string]string{
	"audio/mpeg": ".mp3", "audio/mp3": ".mp3", "audio/mp4": ".m4a", "audio/x-m4a": ".m4a",
	"audio/aac": ".aac", "audio/wav": ".wav", "audio/x-wav": ".wav", "video/mp4": ".mp4",
}

// Download saves a media link into dir and returns the file path. The name
// includes a hash of the URL, so the same link reuses an earlier download.
// progress receives bytes received and the total size, or -1 when unknown.
//
// A link to a web page, such as an episode page a feed lists instead of a
// file, is read for the audio it links to, and that is downloaded.
func Download(ctx context.Context, client *http.Client, rawURL, dir string, progress func(done, total int64)) (string, error) {
	return download(ctx, client, rawURL, dir, progress, true)
}

// download is Download; followPage says whether a web page may stand in for
// the file, so a page that links to itself is not read again and again.
func download(ctx context.Context, client *http.Client, rawURL, dir string, progress func(done, total int64), followPage bool) (string, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", downloadErr(DownloadOpMkdir, err)
	}
	emitDownloadEvent(ctx, DownloadPhaseDirectory, nil)
	name := unsafeName.ReplaceAllString(mediaName(rawURL), "_")
	prefix := study.Digest([]byte(normalizeURL(rawURL)))[:10] + "-"
	if existing, _ := filepath.Glob(filepath.Join(dir, prefix+"*")); len(existing) > 0 {
		for _, p := range existing {
			if !strings.HasSuffix(p, ".part") {
				if info, err := os.Stat(p); err == nil && info.Size() > 0 {
					emitDownloadEvent(ctx, DownloadPhaseCache, nil)
					return p, nil
				}
			}
		}
	}
	resp, err := getCandidates(ctx, client, NCECandidateURLs(rawURL))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if followPage && strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "text/html") {
		page, err := io.ReadAll(io.LimitReader(resp.Body, maxPageBytes))
		if err != nil {
			return "", err
		}
		audio := audioOnPage(page)
		if audio == "" {
			return "", fmt.Errorf("这个页面里没有找到音频：%s", rawURL)
		}
		return download(ctx, client, audio, dir, progress, false)
	}
	if resp.ContentLength > maxMediaBytes {
		return "", errors.New("媒体文件超过 4 GB")
	}
	final, err := finalPath(dir, prefix, name, resp)
	if err != nil {
		return "", err
	}
	return saveBody(ctx, resp, final, progress)
}

// finalPath is where a media response will be kept: its name from the link,
// or from its content type when the link names no media file.
func finalPath(dir, prefix, name string, resp *http.Response) (string, error) {
	if ext := filepath.Ext(name); !mediaExts[strings.ToLower(ext)] {
		kind, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
		name = strings.TrimSuffix(name, ext) + contentTypeExt[kind]
		if contentTypeExt[kind] == "" {
			return "", fmt.Errorf("无法识别媒体格式（%s）", resp.Header.Get("Content-Type"))
		}
	}
	return filepath.Join(dir, prefix+name), nil
}

// saveBody writes a response to final, through a .part file that only becomes
// final once whole.
func saveBody(ctx context.Context, resp *http.Response, final string, progress func(done, total int64)) (string, error) {
	part, err := os.OpenFile(final+".part", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return "", downloadErr(DownloadOpCreate, err)
	}
	defer os.Remove(final + ".part")
	emitDownloadEvent(ctx, DownloadPhaseFile, nil)
	err = copyDownload(part, io.LimitReader(&progressReader{r: resp.Body, total: resp.ContentLength, fn: progress}, maxMediaBytes), DownloadOpReceive, func() {
		emitDownloadEvent(ctx, DownloadPhaseReceive, nil)
	})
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
	if err := os.Rename(final+".part", final); err != nil {
		return final, downloadErr(DownloadOpRename, err)
	}
	emitDownloadEvent(ctx, DownloadPhaseSaved, nil)
	return final, nil
}

// copyDownload copies source to its destination with io.Copy semantics while
// naming the read and write sides separately, so a disk failure is not
// mistaken for a network failure. onData fires once before the first received
// bytes are written.
func copyDownload(dst io.Writer, src io.Reader, readOp DownloadOp, onData func()) error {
	_, err := io.Copy(&downloadWrite{w: dst}, &downloadRead{r: src, op: readOp, onData: onData})
	return err
}

type downloadRead struct {
	r      io.Reader
	op     DownloadOp
	onData func()
	fired  bool
}

func (r *downloadRead) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	if n > 0 && !r.fired {
		r.fired = true
		if r.onData != nil {
			r.onData()
		}
	}
	if err != nil && err != io.EOF {
		return n, downloadErr(r.op, err)
	}
	return n, err
}

type downloadWrite struct {
	w io.Writer
}

func (w *downloadWrite) Write(p []byte) (int, error) {
	n, err := w.w.Write(p)
	if err != nil {
		return n, downloadErr(DownloadOpWrite, err)
	}
	if n < len(p) {
		return n, downloadErr(DownloadOpWrite, io.ErrShortWrite)
	}
	return n, nil
}

var audioLink = regexp.MustCompile(`https?://[^"'\s<>\\]+?\.(?:mp3|m4a)(?:\?[^"'\s<>\\]*)?`)

// audioOnPage returns the first audio file a web page links to, or "".
func audioOnPage(page []byte) string {
	return html.UnescapeString(audioLink.FindString(string(page)))
}

// getCandidates requests each URL in order until one succeeds.
func getCandidates(ctx context.Context, client *http.Client, candidates []string) (*http.Response, error) {
	var lastErr error
	for _, candidate := range candidates {
		resp, err := get(ctx, client, candidate)
		if err == nil {
			return resp, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		lastErr = err
	}
	return nil, lastErr
}

// DownloadText fetches a small text resource such as a transcript.
func DownloadText(ctx context.Context, client *http.Client, rawURL string) ([]byte, error) {
	resp, err := getCandidates(ctx, client, NCECandidateURLs(rawURL))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, (8<<20)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > 8<<20 {
		return nil, errors.New("字幕文件超过 8 MB")
	}
	return data, nil
}

type progressReader struct {
	r     io.Reader
	done  int64
	total int64
	fn    func(done, total int64)
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.done += int64(n)
	if p.fn != nil {
		total := p.total
		if total <= 0 {
			total = -1
		}
		p.fn(p.done, total)
	}
	return n, err
}
