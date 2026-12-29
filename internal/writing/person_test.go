package writing

import "testing"

func TestTheContactPersonOfAnAd(t *testing.T) {
	for ad, want := range map[string]string{
		"Contact: Maria Weber, maria@example.com":                               "Maria Weber",
		"Contact person: Ms Maria Weber":                                        "Ms Weber",
		"If you have questions, please contact Dr. Jane Doe.":                   "Dr. Jane Doe",
		"Hiring manager: Jane O'Neill":                                          "Jane O'Neill",
		"Ansprechpartnerin: Frau Dr. Maria Weber":                               "Frau Dr. Weber",
		"Ihr Ansprechpartner ist Herr Müller-Lüdenscheidt.":                     "Herr Müller-Lüdenscheidt",
		"Richten Sie Ihre Bewerbung an Herrn Jan van der Berg":                  "Herr Jan van der Berg",
		"Ihre Fragen beantwortet Ihnen gerne Frau Weber unter 030 123":          "Frau Weber",
		"Contact : Mme Élise Martin":                                            "Mme Martin",
		"Persona de contacto: Lucía Gómez":                                      "Lucía Gómez",
		"Contact: Human Resources":                                              "",
		"Contact: Acme Vans":                                                    "",
		"Contact us: jobs@example.com":                                          "",
		"Please contact Talent Acquisition.":                                    "",
		"Contact: Berlin Office":                                                "",
		"You contact Customers Daily and write Go.":                             "",
		"Maria Weber founded the company in 2001. You work with Ms Doe's team.": "",
		"": "",
	} {
		if got := PersonIn(ad, "Acme Vans GmbH"); got != want {
			t.Errorf("%q: got %q, want %q", ad, got, want)
		}
	}
}
