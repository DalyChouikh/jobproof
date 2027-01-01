package pay

import (
	"strings"
	"testing"
)

func TestFind(t *testing.T) {
	for text, want := range map[string]string{
		"Commission: $85k-$100k": "",
		"The estimated hourly range for this role is $57/hr for Bachelors and $61/hr for Master’s.": "$57 an hour | $61 an hour",
		"Salary : 1.200 euros gross/month":                                                           "€1,200 a month",
		"Salaire : Entre 1000 € et 1200 € brut / mois":                                               "€1,000 to €1,200 a month",
		"€2,000 - €2,000 a month (gross) - 6 month Internship":                                       "€2,000 a month",
		"Base Salary ranges from $160k - 240k":                                                       "$160,000 to $240,000",
		"$116,000 - $145,000 a year":                                                                 "$116,000 to $145,000 a year",
		"$71.7K–$130K annually":                                                                      "$71,700 to $130,000 a year",
		"OTE ranges from $390 - $400k":                                                               "$390,000 to $400,000 with commission",
		"Salary range starting from $130,000 USD+":                                                   "from $130,000",
		"Contract Day Rate starting from $400.00 USD":                                                "from $400 a day",
		"Competitive compensation package (OTE $80,000 CAD with base salary of $60k CAD)":            "CA$80,000 with commission | CA$60,000",
		"The US base salary range for this role is $95.4K–$190K annually, plus equity and benefits.": "$95,400 to $190,000 a year",
		"The monthly salary range for this position is $5,500 to $9,500.":                            "$5,500 to $9,500 a month",
		"For Colorado-based roles: Minimum annual base salary of $185,000.":                          "from $185,000 a year",
		"For candidates based in Canada, the expected salary range is CAD $244,000 - $305,000.":      "CA$244,000 to CA$305,000",
		"$30 per hour.":                                                                       "$30 an hour",
		"$37-43/hour":                                                                         "$37 to $43 an hour",
		"Wir zahlen 13,50 € pro Stunde":                                                       "€13.50 an hour",
		"Vergütung: 2.000 EUR brutto im Monat":                                                "€2,000 a month",
		"Bruttogehalt von 55.000 bis 65.000 € pro Jahr":                                       "€55,000 to €65,000 a year",
		"Gratification : jusqu'à 1 400 € nets par mois":                                       "up to €1,400 a month after tax",
		"Salary: €2,000/month + €200 meal vouchers":                                           "€2,000 a month",
		"Salaire annuel de 45 000 € à 52 000 €":                                               "€45,000 to €52,000 a year",
		"You get 1,400 euros a month before tax.":                                             "€1,400 a month",
		"As an intern, you'll earn €1,200 a month":                                            "€1,200 a month",
		"Our sellers earn €300 a month on the side":                                           "",
		"Your pay is 3,500 TND a month":                                                       "3,500 TND a month",
		"Een salaris tussen € 4.000 en € 5.250 bruto per maand (op basis van 40 uur)":         "€4,000 to €5,250 a month",
		"Een salaris van € 48.000 tot € 60.000 per jaar":                                      "€48,000 to €60,000 a year",
		"A salary between €5,100 and €5,700 based on 40 hours per week.":                      "€5,100 to €5,700",
		"Salary: €4,000 and 30 days of holiday per year":                                      "€4,000",
		"Compensation: £55K – £75K • Offers Equity • Offers Bonus":                            "£55,000 to £75,000",
		"The premium will consist of an additional $1.50/hr.":                                 "",
		"💸 Stage rémunéré : 1 250 €/mois":                                                     "€1,250 a month",
		"In October 2026, we raised a $250M Series E at a $2.3B valuation":                    "",
		"passing $100M in ARR in 2026 and doubling revenue":                                   "",
		"Expenses reimbursement 800Euro/month":                                                "",
		"Learning budget of €1,000 a year":                                                    "",
		"We pay €50 a month for your gym":                                                     "",
		"Competitive salary and a referral bonus of €3,000":                                   "",
		"average contract values in excess of $250k":                                          "",
		"Drivers saved 568 million euros by carpooling":                                       "",
		"Un premier échange avec Pablo, recruteur (45 min)":                                   "",
		"Today, we manage ~€30m annual spend across 250+ passionate internal contract owners": "",
		"Financial support for home office equipment / 450€":                                  "",
		"Competitive salary. We are 650 people in 12 countries":                               "",
		"the next $10M opportunity lies":                                                      "",
	} {
		var got []string
		for _, r := range Find(text, "") {
			got = append(got, r.String())
		}
		if s := strings.Join(got, " | "); s != want {
			t.Errorf("%q\n got %q\nwant %q", text, s, want)
		}
	}
	if got := Find("€1,100 - €1,300", "Salary"); len(got) != 1 || got[0].String() != "€1,100 to €1,300" {
		t.Errorf("under a heading: %v", got)
	}
}

func TestCompare(t *testing.T) {
	month := Least{1500, "EUR", Month}
	for _, c := range []struct {
		ad            string
		least         Least
		enough, known bool
	}{
		{"Salary: €2,000 a month", month, true, true},
		{"Salary: €1,000 a month", month, false, true},
		{"Salary: €1,000 to €1,600 a month", month, true, true},
		{"Salary: from €1,000 a month", month, true, true},
		{"Salary: €24,000 a year", month, true, true},
		{"Salary: €12,000 a year", month, false, true},
		{"Salary: €1,000 a month", Least{18000, "EUR", Year}, false, true},
		{"Salary: €1,000 a month net", month, false, false},
		{"Salary: $1,000 a month", month, false, false},
		{"Salary: €20 per hour", month, false, false},
		{"Salary: €50,000", month, true, true},
		{"Salary: €1,600", month, false, false},
		{"Salary: €50,000 a year OTE", month, false, false},
	} {
		r := Find(c.ad, "")
		if len(r) != 1 {
			t.Fatalf("%q: %v", c.ad, r)
		}
		enough, known, why := c.least.Compare(r[0])
		if enough != c.enough || known != c.known || known == (why != "") {
			t.Errorf("%q with %s: %v %v %q", c.ad, c.least, enough, known, why)
		}
	}
}

func TestDollars(t *testing.T) {
	r := Range{Min: 1, Max: 1, Currency: dollar}
	for want, countries := range map[string][]string{"CAD": {"CA"}, "USD": {"US", "FR"}, dollar: {"US", "CA"}} {
		if got := r.Dollars(countries).Currency; got != want {
			t.Errorf("%v: %s", countries, got)
		}
	}
	if got := r.Dollars(nil).Currency; got != dollar {
		t.Error(got)
	}
}

func TestField(t *testing.T) {
	for want, r := range map[string][]Range{
		"$123,000 to $168,000 a year": Field(123000, 168000, "USD", "per-year-salary"),
		"$30 an hour":                 Field(30, 30, "USD", "per-hour-wage"),
		"$2,000 to $3,000":            Field(2000, 3000, "USD", "bi-week-salary"),
		"€80,000 to €110,000 a year":  Field(80000, 110000, "EUR", "1 YEAR"),
		"from €1,200 a month":         Field(1200, 0, "EUR", "MONTH"),
	} {
		if len(r) != 1 || r[0].String() != want {
			t.Errorf("%v, want %q", r, want)
		}
	}
	for _, r := range [][]Range{Field(0, 0, "EUR", "MONTH"), Field(1000, 2000, "", "MONTH"), Field(3000, 2000, "EUR", "MONTH")} {
		if r != nil {
			t.Error(r)
		}
	}
}
