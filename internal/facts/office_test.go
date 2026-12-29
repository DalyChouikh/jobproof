package facts

import (
	"testing"

	"github.com/DalyChouikh/jobproof/internal/pay"
	"github.com/DalyChouikh/jobproof/internal/posting"
)

func TestOffice(t *testing.T) {
	for text, want := range map[string]Office{
		"👉Télétravail possible jusqu'à 2 jours/semaine":                                                      {Place: posting.Hybrid, Days: 3},
		"👉Hybrid work model with the possibility to smartworking 2 days a week":                              {Place: posting.Hybrid, Days: 3},
		"👉Flexible Office with minimum 3 days on site and up to 2 days at home":                              {Place: posting.Hybrid, Days: 3},
		"👉Flexible Office with up to 2 days at home":                                                         {Place: posting.Hybrid, Days: 3},
		"Bureau flexible avec au minimum 3 jours sur place et jusqu'à 2 jours à domicile.":                   {Place: posting.Hybrid, Days: 3},
		"👉 Modelo híbrido de trabajo → posibilidad de teletrabajar 2 días a la semana":                       {Place: posting.Hybrid, Days: 3},
		"Modelo de trabalho: CLT com 3 dias presenciais no escritório por semana.":                           {Place: posting.Hybrid, Days: 3},
		"● 1 jour de télétravail par semaine":                                                                {Place: posting.Hybrid, Days: 4},
		"Hybrid working model→ possibility of smart working up to 3 days a week":                             {Place: posting.Hybrid, Days: 2},
		"Hybrid set-up (2- 3 days per week at the office)":                                                   {Place: posting.Hybrid, Days: 2},
		"The role is hybrid, meaning 3x per week at the office.":                                             {Place: posting.Hybrid, Days: 3},
		"this role does require an onsite presence in our Foster City, CA office between 3-5 days per week.": {Place: posting.Hybrid, Days: 3},
		"This hybrid role entails working in the office three days per week in our Foster City office (HQ).": {Place: posting.Hybrid, Days: 3},
		"a strong office presence is expected (4 days out of 5 in the office)":                               {Place: posting.Hybrid, Days: 4},
		"this is an on-site role and requires working from the office five days per week.":                   {Place: posting.OnSite, Days: 5},
		"Zwei Tage pro Woche Homeoffice, der Rest im Büro":                                                   {Place: posting.Hybrid, Days: 3},
		"Remote work is not possible for this role.":                                                         {Place: posting.OnSite, Days: 5},
		"Not a remote position.": {Place: posting.OnSite, Days: 5},
		"The position in based in Zurich, no remote options are possible.":                 {Place: posting.OnSite, Days: 5},
		"This is a full-time, onsite position based in Berlin.":                            {Place: posting.OnSite, Days: 5},
		"Onsite role - office first":                                                       {Place: posting.OnSite, Days: 5},
		"Hybrid or on-site role":                                                           {},
		"We operate as a fully remote, async team.":                                        {Place: posting.Remote},
		"Paris or Full-remote from anywhere in France":                                     {Place: posting.Remote},
		"This is a hybrid role based in our Toronto office.":                               {Place: posting.Hybrid},
		"Mode de travail hybride":                                                          {Place: posting.Hybrid},
		"CDI basé à Paris, avec un mode de travail hybride, ou entièrement en télétravail": {Place: posting.Remote},
		"3. Étude de cas et debrief avec l'équipe - 1h (full remote)":                      {},
		"👉Flexible Office up to 2 days/week":                                               {},
		"a fully remote business case to evaluate your negotiation strategy":               {},
		"Outsight operates a Hybrid SaaS architecture":                                     {},
		"Manage a Hybrid Workforce: provide leadership for a team":                         {},
		"You train the team in our office 2 days per month.":                               {},
		"Remote-friendly environment":                                                      {},
		"Our Car Traffic Remote Monitoring product is trusted by several Tier 1 customers": {},
		"Tradeshow support on site, 3 days a week during the season for our customers":     {},
	} {
		got := find("Intern", text).Office
		if want.Place == "" {
			if got != nil {
				t.Errorf("%q: %+v", text, got)
			}
			continue
		}
		if got == nil || got.Place != want.Place || got.Days != want.Days || got.Quote == "" {
			t.Errorf("%q: %+v, want %+v", text, got, want)
		}
	}
}

func TestOfficeFromTheJobPage(t *testing.T) {
	for _, label := range []posting.Workplace{posting.Hybrid, posting.OnSite} {
		p := &posting.Posting{Title: "Intern", Text: "You write services in Go.", Workplace: label}
		if got := Find(p, now).Office; got == nil || got.Place != label || got.Days != 0 || got.Quote != "" {
			t.Errorf("%s: %+v", label, got)
		}
	}
	p := &posting.Posting{Title: "Intern", Text: "Three days a week in the office.", Workplace: "hybrid"}
	if got := Find(p, now).Office; got == nil || got.Days != 3 {
		t.Errorf("%+v", got)
	}
}

func TestThePageSaysThePeriodOfAnAmount(t *testing.T) {
	const words = "The expected salary range for this role is $240,000 to $320,000."
	f := Find(&posting.Posting{Title: "Engineer", Text: words, Pay: pay.Field(240000, 320000, "USD", "1 YEAR")}, now)
	if len(f.Pay) != 1 || f.Pay[0].Per != pay.Year || f.Pay[0].Quote != words {
		t.Errorf("%+v", f.Pay)
	}
}
