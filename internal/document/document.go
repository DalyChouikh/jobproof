// Package document reads the text of a file, such as a resume. It only reads: the file
// stays where it is, and nothing leaves the computer.
package document

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/giraffesyo/pdf"

	"github.com/DalyChouikh/jobproof/internal/link"
)

const (
	largestFile   = 20 << 20
	longestText   = 200_000
	readingTime   = 20 * time.Second
	fewestLetters = 40
	scrambled     = 0.1 // share of characters that no font could explain
)

type Document struct {
	Path  string
	Text  string
	Links []link.Link
}

// Name is how the user knows the file.
func (d Document) Name() string { return filepath.Base(d.Path) }

var readers = map[string]func(path string, links *marked) (text string, err error){
	".pdf": readPDF, ".docx": readWord, ".odt": readOpenDocument, ".txt": readPlain, ".md": readPlain,
}

// Reads reports whether the path has the name of a file that Read understands.
func Reads(path string) bool {
	return readers[strings.ToLower(filepath.Ext(Clean(path)))] != nil
}

// Read explains in plain words why a file can't be read.
func Read(path string) (Document, error) {
	d := Document{Path: Clean(path)}
	name := "“" + d.Name() + "”"
	info, err := os.Stat(d.Path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return d, fmt.Errorf("there is no file at %s", d.Path)
	case errors.Is(err, fs.ErrPermission):
		return d, fmt.Errorf("I'm not allowed to open %s", d.Path)
	case err != nil:
		return d, fmt.Errorf("I can't open %s", d.Path)
	case info.IsDir():
		return d, fmt.Errorf("%s is a folder; give the file inside it", d.Path)
	case info.Size() == 0:
		return d, fmt.Errorf("%s is empty", name)
	case info.Size() > largestFile:
		return d, fmt.Errorf("%s is larger than %d MB, so it's probably not a resume", name, largestFile>>20)
	}
	ext := strings.ToLower(filepath.Ext(d.Path))
	read, ok := readers[ext]
	switch {
	case slices.Contains([]string{".png", ".jpg", ".jpeg", ".webp", ".heic"}, ext):
		return d, fmt.Errorf("%s is a picture; %s", name, exportAgain)
	case !ok:
		return d, fmt.Errorf("I can't read %s; save it as PDF or Word (.docx) first", name)
	}
	var links marked
	text, err := read(d.Path, &links)
	if errors.Is(err, fs.ErrPermission) {
		return d, fmt.Errorf("I'm not allowed to open %s; close it in other programs and try again", name)
	}
	if err != nil {
		return d, fmt.Errorf("%s %w", name, err)
	}
	d.Text, d.Links = links.take(tidy(text))
	letters, broken := 0, 0
	for _, r := range d.Text {
		switch {
		case r == utf8.RuneError, unicode.Is(unicode.Co, r):
			broken++
		case unicode.IsLetter(r):
			letters++
		}
	}
	switch {
	case float64(broken) > scrambled*float64(letters+broken):
		return d, fmt.Errorf("%s has text that only looks right on screen, and comes out scrambled; %s", name, exportAgain)
	case letters < fewestLetters:
		return d, fmt.Errorf("%s has almost no text; %s", name, exportAgain)
	}
	return d, nil
}

const exportAgain = "export your resume as PDF again from the program you wrote it in"

// Clean understands a path that was pasted or dragged into the terminal.
func Clean(path string) string {
	path = strings.TrimSpace(path)
	for _, q := range []string{`"`, "'"} {
		if len(path) > 1 && strings.HasPrefix(path, q) && strings.HasSuffix(path, q) {
			path = path[1 : len(path)-1]
		}
	}
	if rest, ok := strings.CutPrefix(path, "file://"); ok {
		if plain, err := url.PathUnescape(rest); err == nil {
			path = plain
			if runtime.GOOS == "windows" {
				path = strings.TrimPrefix(path, "/")
			}
		}
	} else if runtime.GOOS != "windows" {
		path = strings.ReplaceAll(path, `\ `, " ") // how other terminals drop a file with spaces
	}
	if rest, ok := strings.CutPrefix(path, "~"); ok && (rest == "" || rest[0] == '/' || rest[0] == '\\') {
		if home, err := os.UserHomeDir(); err == nil {
			path = home + rest
		}
	}
	if full, err := filepath.Abs(path); err == nil {
		return full
	}
	return path
}

func readPDF(path string, links *marked) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	return pdfText(f, info.Size(), links)
}

// PDF reads the text of a file that isn't on the disk.
func PDF(f io.ReaderAt, size int64) (string, []link.Link, error) {
	var links marked
	text, err := pdfText(f, size, &links)
	if err != nil {
		return "", nil, err
	}
	text, found := links.take(text)
	return text, found, nil
}

func pdfText(f io.ReaderAt, size int64, links *marked) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), readingTime)
	defer cancel()
	d, err := pdf.ExtractWithOptions(ctx, f, size, pdf.Options{IncludeAnnotations: true})
	switch {
	case errors.Is(err, pdf.ErrPasswordRequired):
		return "", errors.New("needs a password; save a copy without one")
	case errors.Is(err, context.DeadlineExceeded):
		return "", errors.New("takes too long to read; " + exportAgain)
	case err != nil:
		return "", errors.New("isn't a working PDF file; " + exportAgain)
	}
	pictures := 0
	for i := range d.Pages {
		pictures += d.Pages[i].ImageCount
		links.page(&d.Pages[i])
	}
	text := d.Text()
	if strings.TrimSpace(text) == "" {
		if pictures > 0 {
			return "", errors.New("is a scan: a picture without text; " + exportAgain)
		}
		return "", errors.New("has no text that I can read; " + exportAgain)
	}
	return text, nil
}

// Pages counts the pages of a PDF, and returns 0 when it can't.
func Pages(file []byte) int {
	ctx, cancel := context.WithTimeout(context.Background(), readingTime)
	defer cancel()
	d, err := pdf.ExtractWithOptions(ctx, bytes.NewReader(file), int64(len(file)), pdf.Options{})
	if err != nil {
		return 0
	}
	return len(d.Pages)
}

func readPlain(path string, _ *marked) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	switch {
	case len(b) > 1 && b[0] == 0xff && b[1] == 0xfe:
		return wide(b[2:], func(b []byte) uint16 { return uint16(b[0]) | uint16(b[1])<<8 }), nil
	case len(b) > 1 && b[0] == 0xfe && b[1] == 0xff:
		return wide(b[2:], func(b []byte) uint16 { return uint16(b[1]) | uint16(b[0])<<8 }), nil
	case !utf8.Valid(b):
		r := make([]rune, len(b))
		for i, c := range b {
			r[i] = rune(c)
		}
		return string(r), nil
	}
	return string(b), nil
}

func wide(b []byte, unit func([]byte) uint16) string {
	var u []uint16
	for ; len(b) > 1; b = b[2:] {
		u = append(u, unit(b))
	}
	return string(utf16.Decode(u))
}

var (
	spacedOut  = regexp.MustCompile(`(?:(?:^|\s)[\pL&'’]){4,}(?:$|\s)`)
	blanks     = regexp.MustCompile(`[ \t]+`)
	emptyLines = regexp.MustCompile(`\n{3,}`)
	replaced   = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\f", "\n", "\v", "\n", "\u00a0", " ", "\u202f", " ", "\u2009", " ", "\u00ad", "", "\u200b", "", "\u200c", "", "\u200d", "", "\ufeff", "", "\u2028", "\n")
)

// tidy keeps the words as they are written, and repairs headings that are spaced
// out for looks: "S K I L L S".
func tidy(text string) string {
	text = strings.ToValidUTF8(replaced.Replace(text), "\ufffd")
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		words := strings.Split(line, "  ")
		for j, w := range words {
			words[j] = spacedOut.ReplaceAllStringFunc(w, func(s string) string {
				return " " + strings.Join(strings.Fields(s), "") + " "
			})
		}
		line = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) && r != '\t' {
				return -1
			}
			return r
		}, strings.Join(words, " "))
		lines[i] = strings.TrimSpace(blanks.ReplaceAllString(line, " "))
	}
	text = strings.TrimSpace(emptyLines.ReplaceAllString(strings.Join(lines, "\n"), "\n\n"))
	if r := []rune(text); len(r) > longestText {
		text = string(r[:longestText])
	}
	return text
}
