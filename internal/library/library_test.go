package library

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Augiro/slem/internal/audio"
	"github.com/Augiro/slem/internal/game"
)

var tf2 = game.ByKey("tf2")

func add(t *testing.T, dir, name string, rate int, seconds float64) {
	t.Helper()
	c := audio.Clip{Samples: make([]int16, int(seconds*float64(rate))), Rate: rate}
	if err := audio.WriteWAVFile(filepath.Join(dir, name+".wav"), c); err != nil {
		t.Fatal(err)
	}
}

func names(l *Library) (out []string) {
	for _, t := range l.Tracks() {
		out = append(out, t.Name)
	}
	return out
}

func TestOrderAndTags(t *testing.T) {
	dir := t.TempDir()
	add(t, dir, "banana song", 48000, 0.1)
	add(t, dir, "Air horn-song 2", 48000, 0.1)
	add(t, dir, "kill_Jump say; x", 48000, 0.1)
	l, err := Open(dir, tf2)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(l); !slices.Equal(got, []string{"Air horn-song 2", "banana song", "kill_Jump say; x"}) {
		t.Fatal(got)
	}
	tr := l.Tracks()
	if !slices.Equal(tr[0].Tags, []string{"Air", "horn"}) || !slices.Equal(tr[1].Tags, []string{"banana"}) {
		t.Fatal(tr[0].Tags, tr[1].Tags)
	}
	// Game commands and unusable words are never tags.
	if !slices.Equal(tr[2].Tags, []string{"x"}) {
		t.Fatal(tr[2].Tags)
	}
}

func TestSettingsSurviveRenameAndReopen(t *testing.T) {
	dir := t.TempDir()
	add(t, dir, "a", 48000, 1)
	add(t, dir, "b", 48000, 1)
	l, _ := Open(dir, tf2)
	if err := l.SetHotkey("a", "F1"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetHotkey("b", "F1"); err == nil {
		t.Fatal("the same key was bound twice")
	}
	l.Update([]string{"a"}, func(t *Track) { t.Volume, t.TrimStart, t.TrimEnd = 50, 0.25, 0.5 })
	if err := l.Rename("a", "B"); err == nil {
		t.Fatal("renamed over another track")
	}
	if err := l.Rename("a", "../c"); err == nil {
		t.Fatal("renamed outside the library")
	}
	if err := l.Rename("a", "c"); err != nil {
		t.Fatal(err)
	}
	l, _ = Open(dir, tf2)
	clip, tr, err := l.Load("c")
	if err != nil {
		t.Fatal(err)
	}
	if tr.Hotkey != "F1" || tr.Volume != 50 || len(clip.Samples) != 12000 {
		t.Fatal(tr, len(clip.Samples))
	}
	if err := l.Delete([]string{"c", "../b"}); err != nil {
		t.Fatal(err)
	}
	if got := names(l); !slices.Equal(got, []string{"b"}) {
		t.Fatal(got)
	}
	if _, err := os.Stat(filepath.Join(dir, settingsFile)); !os.IsNotExist(err) {
		t.Fatal("settings of deleted tracks were kept")
	}
}

// The XML is what SLAM's DataContractSerializer writes.
const slamXML = `<ArrayOfSourceGame.track xmlns:i="http://www.w3.org/2001/XMLSchema-instance" xmlns="http://schemas.datacontract.org/2004/07/SLAM"><SourceGame.track><endpos>44100</endpos><hotkey>F2</hotkey><name>trimmed</name><startpos>22050</startpos><tags xmlns:d3p1="http://schemas.microsoft.com/2003/10/Serialization/Arrays"><d3p1:string>trimmed</d3p1:string></tags><volume>150</volume></SourceGame.track><SourceGame.track><endpos>0</endpos><hotkey i:nil="true" /><name>loud</name><startpos>0</startpos><tags xmlns:d3p1="http://schemas.microsoft.com/2003/10/Serialization/Arrays" /><volume>180</volume></SourceGame.track></ArrayOfSourceGame.track>`

func TestImportSLAM(t *testing.T) {
	install := t.TempDir()
	src := filepath.Join(install, "tf2")
	os.MkdirAll(src, 0o755)
	add(t, src, "trimmed", 22050, 2)
	add(t, src, "loud", 22050, 1)
	add(t, src, "taken", 22050, 1)
	os.WriteFile(filepath.Join(src, "TrackSettings.xml"), []byte(slamXML), 0o644)

	dir := t.TempDir()
	add(t, dir, "Taken", 48000, 1)
	l, _ := Open(dir, tf2)

	from, err := SLAMFolder(install, tf2)
	if err != nil || from != src {
		t.Fatal(from, err)
	}
	res, err := l.ImportSLAM(from)
	if err != nil {
		t.Fatal(err)
	}
	if res.Imported != 2 || !slices.Equal(res.Skipped, []string{"taken"}) {
		t.Fatal(res)
	}
	tr, _ := l.Get("trimmed")
	if tr.Hotkey != "F2" || tr.Volume != 150 || tr.TrimStart != 0.5 || tr.TrimEnd != 1 {
		t.Fatalf("%+v", tr)
	}
	if loud, _ := l.Get("loud"); loud.Volume != 180 || loud.Hotkey != "" || loud.Trimmed() {
		t.Fatalf("%+v", loud)
	}
	clip, _, err := l.Load("trimmed")
	if err != nil || len(clip.Samples) != audio.SampleRate/2 {
		t.Fatal(len(clip.Samples), err)
	}
}
