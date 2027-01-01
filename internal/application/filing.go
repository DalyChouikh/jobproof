package application

import (
	"context"
	"errors"

	"github.com/DalyChouikh/jobproof/internal/ask"
)

// filing makes the Word and the PDF file of a letter.
type filing struct {
	*Flow
	letter *Piece
	opens  bool
	desk   *Desk
	file   *Case
}

// File goes from the name on top of a letter to its files.
func (d *Desk) File(c *Case, letter *Piece, opens bool) *Flow {
	x := &filing{letter: letter, opens: opens, desk: d, file: c}
	x.Flow = &Flow{
		questions: ask.InOrder(d.AskName(c.Profile, c.Reach(), false), d.AskReach(c.Profile, c.Reach(), false)),
		finish:    func() error { x.make(false); return nil }, once: true, own: func() *OwnFile { return c.OwnLetter },
	}
	_ = x.goOn()
	return x.Flow
}

func (x *filing) make(over bool) {
	x.work(Task{Says: "Making the files"}, func(ctx context.Context) (func() error, error) {
		made, err := x.desk.Letter(ctx, x.file, x.letter, over)
		if errors.Is(err, ErrChanged) {
			return func() error {
				stop := func() { x.end("") }
				x.sure(askOver("Make a new file in its place?"), func() error { x.make(true); return nil }, stop, stop)
				return nil
			}, nil
		}
		return func() error {
			x.show(&Files{Made: made, Title: "Your letter is ready.", About: "Send it yourself, together with your resume."}, x.opens)
			return nil
		}, err
	})
}
