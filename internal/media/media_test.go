package media

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Augiro/slem/internal/audio"
)

func TestFindSum(t *testing.T) {
	h1 := "4ecf269cf8d492df9a1e5c8b52658a2b531bb18cb7739045229707fa3d8c76b6"
	h2 := "A450F28DE01BCAD49005EB4A1963883E871C19A0A1F642292882E5D079F3482D"
	if got, err := findSum(h2+"  other.exe\n"+h1+"  yt-dlp.exe\n", "yt-dlp.exe"); err != nil || got != h1 {
		t.Fatal(got, err)
	}
	ps := "\r\nAlgorithm : SHA256\r\nHash      : " + h2 + "\r\nPath      : C:\\a\\deno.zip\r\n"
	if got, err := findSum(ps, "deno.zip"); err != nil || got != h2 {
		t.Fatal(got, err)
	}
	if _, err := findSum(h1+"  a\n"+h2+"  b\n", "c"); err == nil {
		t.Fatal("expected an error")
	}
}

func TestUnzipRejectsEscapes(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "a.zip")
	f, _ := os.Create(archive)
	z := zip.NewWriter(f)
	w, _ := z.Create("../escape.txt")
	w.Write([]byte("x"))
	z.Close()
	f.Close()
	out := filepath.Join(dir, "out")
	if err := Unzip(archive, out, nil); err == nil {
		t.Fatal("expected an error")
	}
	if _, err := os.Stat(filepath.Join(dir, "escape.txt")); err == nil {
		t.Fatal("wrote outside the folder")
	}
}

func TestCheckURL(t *testing.T) {
	for _, ok := range []string{"https://www.youtube.com/watch?v=abc", "youtu.be/abc", "https://music.youtube.com/watch?v=a"} {
		if _, err := CheckURL(ok); err != nil {
			t.Error(ok, err)
		}
	}
	for _, bad := range []string{"--exec=calc", "file:///etc/passwd", "https://youtube.com.evil.test/a", "https://evil.test@youtube.com/a", ""} {
		if _, err := CheckURL(bad); err == nil {
			t.Error("accepted", bad)
		}
	}
}

func TestConvert(t *testing.T) {
	ffmpeg, err := FindFFmpeg()
	if err != nil {
		t.Skip("no ffmpeg")
	}
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "-weird name é.wav"), filepath.Join(dir, "out.wav")
	audio.WriteWAVFile(src, audio.Clip{Samples: make([]int16, 22050), Rate: 22050})
	if err := Convert(context.Background(), ffmpeg, src, dst); err != nil {
		t.Fatal(err)
	}
	c, err := audio.ReadWAVFile(dst)
	if err != nil || c.Rate != audio.SampleRate || c.Seconds() < 0.99 {
		t.Fatal(c.Rate, c.Seconds(), err)
	}
	if err := Convert(context.Background(), ffmpeg, src, dst); err == nil {
		t.Fatal("overwrote a track")
	}
}
