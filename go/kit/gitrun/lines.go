package gitrun

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

const (
	// LinesMax is the most lines one Lines call keeps.
	LinesMax = 2000
	// LinesMaxBytes is the most line bytes one Lines call keeps: under the link's message limit with room for JSON escaping.
	LinesMaxBytes = 512 << 10
)

// LinesResult is one page of a committed file: Lines are lines From..To (1-based, To the last one kept, From-1 when none), Total
// the number of lines in the whole file. The next page starts at To+1.
type LinesResult struct {
	Lines           []string
	Total, From, To int
}

// Lines is lines from..to of the file path as commit has it, read in the repository dir on the machine that holds it (Place), so only
// the page crosses a link. to <= 0 means as far as the caps allow. It keeps at most LinesMax lines and LinesMaxBytes of line bytes;
// To says where it stopped. A last line without a newline counts as a line. A line past LinesMaxBytes on its own is refused.
func Lines(dir, commit, path string, from, to int) (LinesResult, error) {
	m, err := On(dir)
	switch {
	case err != nil:
		return LinesResult{}, err
	case m != nil:
		return m.Lines(dir, commit, path, from, to, runLimit)
	}
	return LinesHere(context.Background(), dir, commit, path, from, to, runLimit)
}

// Lines is Lines in a folder here.
func (Local) Lines(dir, commit, path string, from, to int, limit time.Duration) (LinesResult, error) {
	return LinesHere(context.Background(), dir, commit, path, from, to, limit)
}

func fullSha(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for _, c := range s {
		if !strings.ContainsRune("0123456789abcdef", c) {
			return false
		}
	}
	return true
}

// LinesHere is Lines run in dir on this machine, ended by ctx or limit.
func LinesHere(ctx context.Context, dir, commit, path string, from, to int, limit time.Duration) (LinesResult, error) {
	if !fullSha(commit) {
		return LinesResult{}, errors.New("commit is a full commit id")
	}
	if path == "" || strings.ContainsRune(path, 0) || strings.HasPrefix(path, "/") || strings.HasPrefix(path, "./") || strings.HasPrefix(path, "../") {
		return LinesResult{}, errors.New("path is a file path inside the repository")
	}
	from = max(from, 1)
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	cmd := Command(ctx, "cat-file", "blob", commit+":"+path)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "LC_ALL=C")
	var errb bytes.Buffer
	cmd.Stderr = &errb
	out, err := cmd.StdoutPipe()
	if err != nil {
		return LinesResult{}, err
	}
	if err := cmd.Start(); err != nil {
		return LinesResult{}, err
	}
	res, rerr := readLines(out, from, to)
	if rerr != nil {
		cancel()
	}
	werr := cmd.Wait()
	switch {
	case rerr != nil:
		return LinesResult{}, rerr
	case ctx.Err() != nil:
		return LinesResult{}, errors.New("git timed out")
	case werr != nil:
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = werr.Error()
		}
		return LinesResult{}, fmt.Errorf("git cat-file: %s", msg)
	}
	return res, nil
}

func readLines(r io.Reader, from, to int) (LinesResult, error) {
	res := LinesResult{Lines: []string{}, From: from, To: from - 1}
	br := bufio.NewReaderSize(r, 64<<10)
	bytesKept, stopped := 0, false
	for n := 1; ; n++ {
		keep := !stopped && n >= from && (to <= 0 || n <= to)
		var line []byte
		size := 0
		tooLong := false
		eof := false
		for {
			chunk, err := br.ReadSlice('\n')
			size += len(chunk)
			if keep && !tooLong {
				if size > LinesMaxBytes+1 {
					tooLong = true
					line = nil
				} else {
					line = append(line, chunk...)
				}
			}
			if errors.Is(err, bufio.ErrBufferFull) {
				continue
			}
			if err != nil {
				if !errors.Is(err, io.EOF) {
					return LinesResult{}, err
				}
				eof = true
			}
			break
		}
		if eof && size == 0 {
			return res, nil
		}
		res.Total = n
		if keep {
			text := bytes.TrimSuffix(line, []byte("\n"))
			switch {
			case tooLong || len(text) > LinesMaxBytes:
				if len(res.Lines) == 0 {
					return LinesResult{}, fmt.Errorf("line %d is too long to show", n)
				}
				stopped = true
			case len(res.Lines) >= LinesMax || bytesKept+len(text) > LinesMaxBytes:
				stopped = true
			default:
				res.Lines = append(res.Lines, string(text))
				bytesKept += len(text)
				res.To = n
			}
		}
		if eof {
			return res, nil
		}
	}
}
