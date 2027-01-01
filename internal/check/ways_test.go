package check

import (
	"errors"
	"slices"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/source"
)

func TestWaysOn(t *testing.T) {
	blocked := &UnreadableError{Reason: "it needs a browser"}
	for _, x := range []struct {
		err            error
		newSite, opens bool
		want           []string
	}{
		{source.ErrNeverOpened, true, true, []string{PasteText, OtherLink}},
		{source.ErrGeneralPage, false, true, []string{OtherLink, PasteText}},
		{source.ErrGeneralPage, true, true, []string{OtherLink, SearchSite, PasteText}},
		{blocked, true, true, []string{OpenPage, PasteText, SameLink, OtherLink}},
		{blocked, true, false, []string{PasteText, SameLink, OtherLink}},
		{errors.New("the disk is full"), true, true, nil},
	} {
		why, f := WaysOn(x.err, x.newSite, x.opens)
		var got []string
		if f != nil {
			for _, o := range f.Options {
				got = append(got, o.Value)
			}
		}
		if !slices.Equal(got, x.want) || (why == "") != (x.want == nil) {
			t.Errorf("%v: %v because %q, want %v", x.err, got, why, x.want)
		}
	}
}
