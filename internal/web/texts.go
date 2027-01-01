package web

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/application"
	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/sentence"
	"github.com/DalyChouikh/jobproof/internal/when"
	"github.com/DalyChouikh/jobproof/internal/writing"
)

type (
	// Need is one thing that an application can need. It has a text when it's written already.
	Need struct {
		Make  Making `json:"make"`
		Text  int64  `json:"text,omitzero"`
		Name  string `json:"name"`
		Note  string `json:"note"`
		Why   string `json:"why,omitzero"`
		Ready bool   `json:"ready"`
		Now   bool   `json:"now"`
	}
	Text struct {
		ID       int64           `json:"id"`
		Kind     Making          `json:"kind"`
		Name     string          `json:"name"`
		Question string          `json:"question,omitzero"`
		Subject  string          `json:"subject,omitzero"`
		Text     string          `json:"text"`
		By       string          `json:"by,omitzero"`
		State    string          `json:"state"`
		Next     string          `json:"next,omitzero"`
		ToFix    int             `json:"toFix"`
		Found    []Remark        `json:"found"`
		File     string          `json:"file,omitzero"` // the letter as a file, and since when
		MayAsk   string          `json:"mayAsk,omitzero"`
		Tips     []writing.Tip   `json:"tips"`
		Proofs   []writing.Proof `json:"proofs"`
	}
	Remark struct {
		writing.Finding
		CanConfirm bool `json:"canConfirm"` // only the user knows if it's true
	}
	NewText struct {
		TextID
		Subject string `json:"subject,omitzero"`
		Body    string `json:"body"`
	}
	SavedOrFound struct {
		ID   int64  `json:"id,omitzero"`
		Link string `json:"link,omitzero"`
	}
	TrueWords struct {
		TextID
		Words string `json:"words"`
	}
)

// caseOf opens a saved job by its number, and one that a search found by its link.
func (s *server) caseOf(in SavedOrFound) (*application.Case, error) {
	if in.ID != 0 {
		return s.env.Desk.Open(in.ID)
	}
	a, err := s.lead(in.Link)
	if err == nil {
		return s.env.Desk.Preview(a)
	}
	id, err := s.savedFrom(in.Link)
	if err != nil {
		return nil, err
	}
	return s.env.Desk.Open(id)
}

func (s *server) needs(_ context.Context, in SavedOrFound) ([]Need, error) {
	c, err := s.caseOf(in)
	if err != nil {
		return nil, err
	}
	var out []Need
	for _, x := range c.Items() {
		n := Need{Make: Making(x.Kind), Name: x.Name, Note: sentence.Capital(x.Note), Why: sentence.Of(x.Why), Ready: x.Ready, Now: x.Now}
		if x.Kind == "" {
			n.Make = TheResume
		}
		if x.Piece != nil {
			n.Text = x.Piece.ID
		}
		out = append(out, n)
	}
	return out, nil
}

func pieceIn(c *application.Case, id int64) (*application.Piece, error) {
	i := slices.IndexFunc(c.Pieces, func(p application.Piece) bool { return p.ID == id })
	if i < 0 {
		return nil, errors.New("this text isn't there any more")
	}
	return &c.Pieces[i], nil
}

func (s *server) piece(in TextID) (*application.Case, *application.Piece, error) {
	c, err := s.env.Desk.Open(in.Job)
	if err != nil {
		return nil, nil, err
	}
	p, err := pieceIn(c, in.Text)
	return c, p, err
}

func (s *server) text(_ context.Context, in TextID) (Text, error) {
	c, p, err := s.piece(in)
	if err != nil {
		return Text{}, err
	}
	return textOf(c, p)
}

func textOf(c *application.Case, p *application.Piece) (Text, error) {
	found, err := c.Check(p)
	if err != nil {
		return Text{}, err
	}
	b, err := c.Brief(p.Order)
	if err != nil {
		return Text{}, err
	}
	out := Text{
		ID: p.ID, Kind: Making(p.Order.Kind), Name: p.Order.Kind.Label(), Question: p.Order.Question, Subject: p.Subject, Text: p.Text, By: p.By,
		State: application.Clean, Next: application.ThenSend, ToFix: writing.ToFix(found), MayAsk: application.MayAsk(b), Tips: b.Tips, Proofs: p.Proofs,
	}
	if out.ToFix > 0 {
		out.State, out.Next = application.Left(found), ""
	}
	confirmable := writing.Confirmable(found)
	for _, f := range found {
		f.Why = sentence.Of(f.Why)
		out.Found = append(out.Found, Remark{f, slices.Contains(confirmable, f.Words)})
	}
	if own := c.OwnLetter; p.Order.Kind == writing.Letter && own != nil {
		out.File = own.Name() + ", made " + when.InWords(own.Day())
	}
	return out, nil
}

func (s *server) saveText(_ context.Context, in NewText) (Text, error) {
	return s.rewrite(in.TextID, func(p *application.Piece) {
		if subject := strings.TrimSpace(in.Subject); subject != "" {
			p.Subject = subject
		}
		p.Text = strings.TrimSpace(in.Body)
	})
}

func (s *server) confirmWords(_ context.Context, in TrueWords) (Text, error) {
	return s.rewrite(in.TextID, func(p *application.Piece) { p.Confirm(in.Words) })
}

func (s *server) rewrite(in TextID, how func(*application.Piece)) (Text, error) {
	c, p, err := s.piece(in)
	if err != nil {
		return Text{}, err
	}
	how(p)
	if err := s.env.Desk.Save(in.Job, p); err != nil {
		return Text{}, err
	}
	return textOf(c, p)
}

func (s *server) askToRemove(_ context.Context, in TextID) (Talk, error) {
	c, p, err := s.piece(in)
	if err != nil {
		return Talk{}, err
	}
	said := ""
	question := ask.Question{
		Field: func() *ask.Field { return c.AskRemove(p) },
		Take: func(v []string) error {
			if v[0] == ask.No {
				return nil
			}
			err := s.env.Desk.Remove(c, p, true)
			if err == nil {
				said = "Removed."
			}
			return err
		},
	}
	return s.talks.begin(ask.InOrder(question), func() string { return said }, s.work.dataChanged), nil
}
