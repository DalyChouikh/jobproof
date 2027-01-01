package check

import (
	"errors"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/source"
)

// What to do about a link that gave no job.
const (
	OpenPage   = "show" // in the user's own browser, to copy its text
	PasteText  = "paste"
	SameLink   = "again"
	OtherLink  = "link"
	SearchSite = "site"
)

// WaysOn explains why a link gave no job, and offers what to do about it. The field is nil
// for a fault that has nothing to do with the page.
func WaysOn(err error, newSite, opens bool) (why string, f *ask.Field) {
	paste := ask.Option{Value: PasteText, Label: "Paste the text of the job"}
	other := ask.Option{Value: OtherLink, Label: "Try another link"}
	f = &ask.Field{Ask: "How do you want to go on?"}
	var unreadable *UnreadableError
	switch {
	case errors.Is(err, source.ErrNeverOpened):
		f.Options = []ask.Option{paste, other}
	case errors.Is(err, source.ErrGeneralPage):
		f.Options = []ask.Option{other}
		if newSite {
			f.Options = append(f.Options, ask.Option{Value: SearchSite, Label: "Look for jobs on this site"})
		}
		f.Options = append(f.Options, paste)
	case errors.As(err, &unreadable):
		if opens {
			f.Options = []ask.Option{{Value: OpenPage, Label: "Open it in my browser, to copy its text"}}
		}
		f.Options = append(f.Options, paste, ask.Option{Value: SameLink, Label: "Try the same link again"}, other)
		return err.Error() + ". The job may still be open", f
	default:
		return "", nil
	}
	return err.Error(), f
}
