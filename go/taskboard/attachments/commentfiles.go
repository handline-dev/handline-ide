package attachments

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/protocol/rpc"
)

// A comment's files are copied into the store and linked by id, so they never sit in a worktree.

const Markdown = "text/markdown"

var byExt = map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp", ".md": Markdown,
	".mp4": "video/mp4", ".mov": "video/quicktime", ".m4a": "audio/mp4", ".mp3": "audio/mpeg", ".wav": "audio/wav"}

// videos are the video types a comment carries, checked by their first bytes, by the extension they are stored with.
var videos = map[string]string{"video/mp4": "mp4", "video/quicktime": "mov"}

// audios are the sound types a comment carries, checked by their first bytes, by the extension they are stored with. An MP4 with no
// video track is one (a voice memo saved as .mp4).
var audios = map[string]string{"audio/mp4": "m4a", "audio/mpeg": "mp3", "audio/wav": "wav"}

// MaxVideo is the bytes of one video or sound a comment carries.
const MaxVideo = 100 << 20

// media is whether mime is a video or a sound, which a comment carries up to MaxVideo.
func media(mime string) bool {
	_, video := videos[mime]
	_, audio := audios[mime]
	return video || audio
}

func ext(mime string) string {
	if mime == Markdown {
		return "md"
	}
	if e, ok := videos[mime]; ok {
		return e
	}
	if e, ok := audios[mime]; ok {
		return e
	}
	return kinds[mime]
}

// extOf is the ending a file is stored with: the one finish chose for it (Info.Ending), which a file of a type it had no ending for
// keeps when its type gets one, else its type's.
func extOf(i Info) string {
	if i.Ending != "" {
		return i.Ending
	}
	if e := ext(i.Mime); e != "" {
		return e
	}
	return "bin"
}

// endingFor is the ending a file of another type than an image or Markdown is stored with: the one its name ends in when that is letters
// and digits and at most 8 long, else bin. A tool picks image and PDF handling by ending, so an image ending is never taken from a name
// (only an image's bytes are checked as an image), and pdf only when the bytes begin as a PDF does.
func endingFor(name string, head []byte) string {
	e := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	switch {
	case e == "" || len(e) > 8 || strings.Trim(e, "abcdefghijklmnopqrstuvwxyz0123456789") != "":
		return "bin"
	case e == "png" || e == "jpg" || e == "jpeg" || e == "gif" || e == "webp" || e == "mp4" || e == "mov" || e == "m4a" || e == "mp3" || e == "wav":
		return "bin"
	case e == "pdf" && !bytes.HasPrefix(head, []byte("%PDF-")):
		return "bin"
	}
	return e
}

// FileMime checks an image, a video or a sound by its first bytes, not only its ending; an MP4 with no video track is a sound.
func FileMime(name string, b []byte) (string, error) {
	mime, ok := byExt[strings.ToLower(filepath.Ext(name))]
	_, video := videos[mime]
	_, audio := audios[mime]
	switch {
	case !ok:
		return "", rpc.BadParam(name+" is not a PNG, JPEG, GIF, WebP, MP4, MOV, M4A, MP3, WAV or .md file", "files")
	case audio:
		if !isAudio(b, mime) {
			return "", rpc.BadParam(name+" is not "+mime+" by its first bytes", "files")
		}
	case mime == "video/mp4" && isVideo(b) && !hasVideoTrack(b):
		return "audio/mp4", nil
	case mime == Markdown:
		if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
			return "", rpc.BadParam(name+" is not text", "files")
		}
	case video:
		if !isVideo(b) {
			return "", rpc.BadParam(name+" is not "+mime+" by its first bytes", "files")
		}
	case Sniff(b) != mime:
		return "", rpc.BadParam(name+" is not "+mime+" by its first bytes", "files")
	}
	return mime, nil
}

// Add keeps b unclaimed, so it is swept after UnsentTTL unless a comment links it.
func (s *Store) Add(name, mime string, b []byte) (Info, error) {
	return s.add(newID(), name, mime, b)
}

func (s *Store) add(id, name, mime string, b []byte) (Info, error) {
	if err := s.ensure(); err != nil {
		return Info{}, err
	}
	im := stored{Info: Info{ID: id, Name: FileName(name), Mime: mime, Bytes: int64(len(b))}, Created: s.now().Unix()}
	if ext(mime) == "" {
		im.Ending = endingFor(im.Name, b[:min(len(b), 16)])
	}
	if err := os.WriteFile(s.Path(im.Info), b, 0o600); err != nil {
		return Info{}, err
	}
	if _, image := kinds[mime]; image {
		im.Width, im.Height = dimensions(s.Path(im.Info), mime)
	}
	if err := writeJSON(s.sub("meta", im.ID+".json"), im); err != nil {
		os.Remove(s.Path(im.Info))
		return Info{}, err
	}
	return im.Info, nil
}

func FilePaths(p map[string]any) ([]string, error) {
	v, ok := p["files"]
	if !ok || v == nil {
		return nil, nil
	}
	list, ok := v.([]any)
	if !ok || len(list) > MaxPerMessage {
		return nil, rpc.BadParam(fmt.Sprintf("files is a list of at most %d absolute file paths", MaxPerMessage), "files")
	}
	paths := make([]string, len(list))
	for i, x := range list {
		if paths[i], ok = x.(string); !ok {
			return nil, rpc.BadParam(fmt.Sprintf("files is a list of at most %d absolute file paths", MaxPerMessage), "files")
		}
	}
	return paths, nil
}

// AddFiles reads and keeps the files at paths; one never linked is swept like an unsent upload.
func (s *Store) AddFiles(q db.Q, home, by string, founder bool, paths []string) ([]Info, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	roots, err := Roots(q, home, by, founder)
	if err != nil {
		return nil, err
	}
	out := make([]Info, 0, len(paths))
	for _, path := range paths {
		max := int64(MaxImage)
		if media(byExt[strings.ToLower(filepath.Ext(path))]) {
			max = MaxVideo
		}
		b, err := ReadUnder(path, roots, max, "file", "files")
		if err != nil {
			return nil, err
		}
		mime, err := FileMime(path, b)
		if err != nil {
			return nil, err
		}
		info, err := s.Add(filepath.Base(path), mime, b)
		if err != nil {
			return nil, err
		}
		out = append(out, info)
	}
	posters(out)
	return out, nil
}

// isVideo is whether b begins as an MP4 or QuickTime file does: an ftyp box first, or for an older QuickTime one of its top-level boxes.
func isVideo(b []byte) bool {
	if len(b) < 8 {
		return false
	}
	switch string(b[4:8]) {
	case "ftyp", "moov", "mdat", "wide", "free":
		return true
	}
	return false
}

// isAudio is whether b begins as a sound of mime does: an MP4's ftyp box, an MP3's ID3 tag or frame sync, a WAV's RIFF WAVE header.
func isAudio(b []byte, mime string) bool {
	switch mime {
	case "audio/mp4":
		return len(b) >= 8 && string(b[4:8]) == "ftyp"
	case "audio/mpeg":
		return bytes.HasPrefix(b, []byte("ID3")) || mpegFrame(b)
	case "audio/wav":
		return len(b) >= 12 && bytes.HasPrefix(b, []byte("RIFF")) && string(b[8:12]) == "WAVE"
	}
	return false
}

// mpegFrame is whether b begins with an MPEG audio frame header: the frame sync, a version, a layer, a bit rate and a sample rate that
// are not reserved (so an AAC stream, whose layer bits are 00, is not one).
func mpegFrame(b []byte) bool {
	return len(b) >= 3 && b[0] == 0xff && b[1]&0xe0 == 0xe0 && b[1]&0x18 != 0x08 && b[1]&0x06 != 0 && b[2]>>4 != 0xf && (b[2]>>2)&3 != 3
}

// hasVideoTrack is whether an MP4 has a track whose handler is video (moov/trak/mdia/hdlr of type vide). One whose boxes on that way
// cannot be read counts as a video, as every MP4 did before sounds were told apart.
func hasVideoTrack(b []byte) bool {
	moov, ok := box(b, "moov")
	if !ok {
		return true
	}
	for rest := moov; len(rest) > 0; {
		trak, next, ok := nextBox(rest, "trak")
		if !ok {
			return !wellFormed(rest)
		}
		rest = next
		mdia, ok := box(trak, "mdia")
		if !ok {
			if !wellFormed(trak) {
				return true
			}
			continue
		}
		hdlr, ok := box(mdia, "hdlr")
		if !ok && !wellFormed(mdia) || ok && (len(hdlr) < 12 || string(hdlr[8:12]) == "vide") {
			return true
		}
	}
	return false
}

// wellFormed is whether b is whole boxes, each size within it.
func wellFormed(b []byte) bool {
	for len(b) > 0 {
		if len(b) < 8 {
			return false
		}
		_, rest, ok := nextBox(b, string(b[4:8]))
		if !ok {
			return false
		}
		b = rest
	}
	return true
}

// box is the body of the first box of kind among the boxes b holds.
func box(b []byte, kind string) ([]byte, bool) {
	body, _, ok := nextBox(b, kind)
	return body, ok
}

// nextBox is the body of the first box of kind among the boxes b holds, and the boxes after it.
func nextBox(b []byte, kind string) (body, rest []byte, ok bool) {
	for len(b) >= 8 {
		size, head := uint64(binary.BigEndian.Uint32(b)), uint64(8)
		switch size {
		case 0: // to the end
			size = uint64(len(b))
		case 1: // a 64-bit size follows the kind
			if len(b) < 16 {
				return nil, nil, false
			}
			size, head = binary.BigEndian.Uint64(b[8:16]), 16
		}
		if size < head || size > uint64(len(b)) {
			return nil, nil, false
		}
		if string(b[4:8]) == kind {
			return b[head:size], b[size:], true
		}
		b = b[size:]
	}
	return nil, nil, false
}

// posters gives each video the image sent with it under the same name (demo.mp4 and demo.png) as its poster, the frame its thumbnail shows.
func posters(files []Info) {
	stem := func(name string) string { return strings.TrimSuffix(name, filepath.Ext(name)) }
	for i, v := range files {
		if _, video := videos[v.Mime]; !video {
			continue
		}
		for _, im := range files {
			if _, image := kinds[im.Mime]; image && stem(im.Name) == stem(v.Name) {
				files[i].Poster = im.ID
			}
		}
	}
}

// imagesOf is the images among infos, the files a chat message shows.
func imagesOf(infos []Info) []Info {
	var out []Info
	for _, in := range infos {
		if _, image := kinds[in.Mime]; image {
			out = append(out, in)
		}
	}
	return out
}

// AddImages is AddFiles for a message: only images, which a chat shows.
func (s *Store) AddImages(q db.Q, home, by string, founder bool, paths []string) ([]Info, error) {
	for _, p := range paths {
		if _, image := kinds[byExt[strings.ToLower(filepath.Ext(p))]]; !image {
			return nil, rpc.BadParam(p+" is not an image: a message carries PNG, JPEG, GIF or WebP files", "files")
		}
	}
	return s.AddFiles(q, home, by, founder, paths)
}

// Carry records files as the images of message rid and claims them.
func (s *Store) Carry(q db.Q, rid int64, files []Info) error {
	return s.keep(files, func() error { return Record(q, rid, files) })
}

// CarryAll records the images among files as message rid's and keeps every file KeepFor: a message shows only images, and names the rest
// by path in its text.
func (s *Store) CarryAll(q db.Q, rid int64, files []Info) error {
	return s.keep(files, func() error {
		if images := imagesOf(files); len(images) > 0 {
			return Record(q, rid, images)
		}
		return nil
	})
}

func (s *Store) AttachComment(q db.Q, mid int64, files []Info) error {
	return s.keep(files, func() error { return LinkComment(q, mid, files) })
}

// keep links files with link, then claims them; no files is nothing to do.
func (s *Store) keep(files []Info, link func() error) error {
	if len(files) == 0 {
		return nil
	}
	if err := link(); err != nil {
		return err
	}
	ids := make([]string, len(files))
	for i, f := range files {
		ids[i] = f.ID
	}
	_, err := s.Claim(ids)
	return err
}

func commentKey(mid int64) string { return fmt.Sprintf("comment-files:%d", mid) }

func LinkComment(q db.Q, mid int64, infos []Info) error {
	b, err := json.Marshal(infos)
	if err != nil {
		return err
	}
	return db.SetMeta(q, commentKey(mid), string(b))
}

// UnlinkComment forgets the files of a deleted comment: they are kept KeepFor from their claim, then swept.
func UnlinkComment(q db.Q, mid int64) error {
	return db.ClearMeta(q, commentKey(mid))
}

func CommentFiles(q db.Q, mid int64) ([]Info, error) {
	v, ok, err := db.Meta(q, commentKey(mid))
	if err != nil || !ok {
		return nil, err
	}
	var infos []Info
	if json.Unmarshal([]byte(v), &infos) != nil {
		return nil, nil
	}
	return infos, nil
}

const commentFilesHeld = `SELECT tm.task_id AS tid, m.value AS text FROM meta m JOIN task_comments tm ON m.name = 'comment-files:' || tm.id`

// FileMap gives the path only withPath, since only an agent reads files by path.
func (s *Store) FileMap(in Info, withPath bool) map[string]any {
	kind := "image"
	if in.Mime == Markdown {
		kind = "markdown"
	}
	m := map[string]any{"id": in.ID, "kind": kind, "name": in.Name, "mime": in.Mime, "bytes": in.Bytes}
	if _, audio := audios[in.Mime]; audio {
		m["kind"] = "audio"
	}
	if _, video := videos[in.Mime]; video {
		m["kind"], m["poster"] = "video", nil
		if in.Poster != "" {
			m["poster"] = in.Poster
		}
	}
	if _, err := s.Lookup(in.ID); err != nil {
		m["gone"] = true
		if s.Removed(in.ID) {
			m["removed"] = true
		}
	} else {
		if in.Width > 0 && in.Height > 0 {
			m["width"], m["height"] = in.Width, in.Height
		}
		if withPath {
			m["path"] = s.Path(in)
		}
	}
	return m
}

// FileLines leaves out a file no longer kept.
func (s *Store) FileLines(infos []Info) string {
	var lines []string
	for _, in := range infos {
		if _, err := s.Lookup(in.ID); err == nil {
			lines = append(lines, FileLine(len(lines)+1, s.Path(in), in.Mime, in.Bytes))
		}
	}
	return strings.Join(lines, "\n")
}

// FileLine takes where as a name for a reader not given the path.
func FileLine(n int, where, mime string, bytes int64) string {
	return fmt.Sprintf("[file %d: %s (%s, %s)]", n, where, mime, size(bytes))
}

var fileLine = regexp.MustCompile(`\A\[file \d+: .*\]\z`)

// SplitFileLines takes the FileLines off the end of a text told with them.
func SplitFileLines(told string) (text string, files []string) {
	lines := strings.Split(told, "\n")
	n := len(lines)
	for n > 1 && fileLine.MatchString(lines[n-1]) {
		n--
	}
	return strings.Join(lines[:n], "\n"), lines[n:]
}
