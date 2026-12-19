package attachments

import (
	"strings"
	"testing"
)

// A comment carries an MP4 or MOV video checked by its first bytes; an image sent with it under the same name is its poster.
func TestAVideoIsCheckedByItsBytesAndTakesItsSameNamedPictureAsPoster(t *testing.T) {
	for name, b := range map[string]string{"a.mp4": "\x00\x00\x00\x18ftypisom", "a.MOV": "\x00\x00\x00\x14ftypqt  ", "old.mov": "\x00\x00\x00\x08wide"} {
		if mime, err := FileMime(name, []byte(b)); err != nil || videos[mime] == "" {
			t.Errorf("%s: %q %v", name, mime, err)
		}
	}
	for name, b := range map[string]string{"a.mp4": "\x89PNG\r\n\x1a\n", "b.mov": "short", "c.avi": "\x00\x00\x00\x18ftypisom"} {
		if _, err := FileMime(name, []byte(b)); err == nil {
			t.Errorf("%s was taken", name)
		}
	}
	files := []Info{{ID: "v", Name: "demo.mp4", Mime: "video/mp4"}, {ID: "p", Name: "demo.png", Mime: "image/png"},
		{ID: "o", Name: "other.png", Mime: "image/png"}, {ID: "w", Name: "lone.mov", Mime: "video/quicktime"}}
	posters(files)
	if files[0].Poster != "p" || files[3].Poster != "" || files[1].Poster != "" {
		t.Fatalf("%+v", files)
	}
	s := New(t.TempDir())
	if m := s.FileMap(files[0], false); m["kind"] != "video" || m["poster"] != "p" {
		t.Fatalf("%v", m)
	}
	if m := s.FileMap(files[3], false); m["kind"] != "video" || m["poster"] != nil {
		t.Fatalf("%v", m)
	}
	if _, err := s.AddImages(nil, "", "", true, []string{"/x/demo.mp4"}); err == nil {
		t.Fatal("a message took a video")
	}
}

// mp4 is an MP4 with an ftyp box and one track per handler, the moov after an mdat as a voice memo writes it.
func mp4(handlers ...string) []byte {
	b := func(kind string, body ...[]byte) []byte {
		var in []byte
		for _, x := range body {
			in = append(in, x...)
		}
		n := len(in) + 8
		return append([]byte{byte(n >> 24), byte(n >> 16), byte(n >> 8), byte(n), kind[0], kind[1], kind[2], kind[3]}, in...)
	}
	var traks [][]byte
	for _, h := range handlers {
		hdlr := b("hdlr", []byte("\x00\x00\x00\x00\x00\x00\x00\x00"+h+"\x00\x00\x00\x00"))
		traks = append(traks, b("trak", b("tkhd", make([]byte, 4)), b("mdia", b("mdhd", make([]byte, 4)), hdlr)))
	}
	out := b("ftyp", []byte("M4A isom"))
	out = append(out, b("mdat", make([]byte, 16))...)
	return append(out, b("moov", append([][]byte{b("mvhd", make([]byte, 4))}, traks...)...)...)
}

// A comment carries an M4A, MP3 or WAV sound checked by its first bytes, and an MP4 with no video track is a sound too.
func TestASoundIsCheckedByItsBytesAndAnMP4WithNoVideoTrackIsOne(t *testing.T) {
	for _, c := range []struct {
		name string
		b    []byte
		want string
	}{
		{"memo.m4a", mp4("soun"), "audio/mp4"}, {"memo.mp4", mp4("soun"), "audio/mp4"}, {"clip.mp4", mp4("soun", "vide"), "video/mp4"},
		{"a.mp3", []byte("ID3\x04\x00"), "audio/mpeg"}, {"b.MP3", []byte("\xff\xfb\x90\x00"), "audio/mpeg"},
		{"c.wav", []byte("RIFF\x24\x00\x00\x00WAVEfmt "), "audio/wav"},
	} {
		if mime, err := FileMime(c.name, c.b); err != nil || mime != c.want {
			t.Errorf("%s: %q %v", c.name, mime, err)
		}
	}
	for name, b := range map[string]string{"a.m4a": "ID3\x04", "b.mp3": "RIFF\x24\x00\x00\x00WAVE", "c.wav": "RIFF\x24\x00\x00\x00WEBP", "d.wav": "RIFF"} {
		if _, err := FileMime(name, []byte(b)); err == nil {
			t.Errorf("%s was taken", name)
		}
	}
	for _, bad := range [][]byte{mp4("soun")[:len(mp4("soun"))-3], []byte("\x00\x00\x00\x18ftypisom\xff\xff\xff\xffmoov")} {
		if !hasVideoTrack(bad) {
			t.Errorf("a cut or broken MP4 is not kept as a video: %q", bad)
		}
	}
	s := New(t.TempDir())
	const noPath, founder = false, true
	in := Info{ID: "a", Name: "memo.mp4", Mime: "audio/mp4"}
	if m := s.FileMap(in, noPath); m["kind"] != "audio" || m["poster"] != nil {
		t.Fatalf("%v", m)
	}
	if extOf(in) != "m4a" || extOf(Info{Mime: "audio/mpeg"}) != "mp3" || extOf(Info{Mime: "audio/wav"}) != "wav" {
		t.Fatal("a sound's ending")
	}
	if _, err := s.AddImages(nil, "", "", founder, []string{"/x/memo.m4a"}); err == nil {
		t.Fatal("a message took a sound")
	}
}

// The MP4 boxes are read within their sizes: an odd or broken size never panics, and a broken box on the way to the handlers keeps it a video.
func TestAnMP4sBoxesAreReadWithinTheirSizes(t *testing.T) {
	sound := mp4("soun")
	moov := bytesIndex(sound, "moov") - 4 // where the moov box starts
	for name, c := range map[string]struct {
		b    []byte
		want bool
	}{
		"no moov":             {[]byte("\x00\x00\x00\x10ftypM4A isom"), true},
		"a size of 0":         {append(append([]byte{}, sound[:moov]...), append([]byte("\x00\x00\x00\x00"), sound[moov+4:]...)...), false},
		"a size under 8":      {append(append([]byte{}, sound[:moov]...), append([]byte("\x00\x00\x00\x05"), sound[moov+4:]...)...), true},
		"a 64-bit size":       {[]byte("\x00\x00\x00\x01moov\x00\x00\x00\x00\x00\x00\x00\x10"), false},
		"a 64-bit size short": {[]byte("\x00\x00\x00\x01moov\x00\x00\x00\x00\x00\x00\x00\x08"), true},
		"a 64-bit size huge":  {[]byte("\x00\x00\x00\x01moov\xff\xff\xff\xff\xff\xff\xff\xff"), true},
		"a cut size field":    {[]byte("\x00\x00\x00\x01moov\x00\x00"), true},
		"a broken trak":       {[]byte("\x00\x00\x00\x14moov\x00\x00\x00\x0ctrak\x00\x00\x00\xffmdia"), true},
		"a trak with no mdia": {[]byte("\x00\x00\x00\x18moov\x00\x00\x00\x10trak\x00\x00\x00\x08tkhd"), false},
	} {
		if got := hasVideoTrack(c.b); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
	for name, b := range map[string]string{"AAC": "\xff\xf1\x50\x80", "a reserved layer": "\xff\xf9\x90\x00", "a bad bit rate": "\xff\xfb\xf0\x00",
		"a reserved sample rate": "\xff\xfb\x9c\x00", "cut": "\xff\xfb"} {
		if mpegFrame([]byte(b)) {
			t.Errorf("%s taken as an MP3 frame", name)
		}
	}
	if extOf(Info{Mime: "audio/mpeg", Ending: "mpga"}) != "mpga" {
		t.Fatal("a file kept with its own ending is not found under its type's")
	}
}

func bytesIndex(b []byte, s string) int { return strings.Index(string(b), s) }
