package main

import (
	"flag"
	"fmt"
	"os"

	"earloop/internal/desktop"
)

func main() {
	base, err := os.UserConfigDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	data := flag.String("data-dir", "", "学习记录和设置目录，默认用设置里选的目录")
	media := flag.String("media", "", "启动时添加的本地媒体")
	subtitle := flag.String("subtitle", "", "与媒体配套的 SRT/VTT 字幕")
	flag.Parse()
	if (*media == "") != (*subtitle == "") {
		fmt.Fprintln(os.Stderr, "-media 和 -subtitle 必须一起提供")
		os.Exit(2)
	}
	if *data == "" {
		// A change of the data folder made in the settings happens now, before
		// anything is opened. A failure leaves the old folder in use.
		if err := desktop.ApplyPendingMove(base); err != nil {
			fmt.Fprintln(os.Stderr, "迁移数据目录失败：", err)
		}
		*data = desktop.ResolveDataDir(base)
	}
	if err := desktop.Run(*data, *media, *subtitle); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
