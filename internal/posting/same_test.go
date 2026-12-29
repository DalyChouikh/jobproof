package posting

import "testing"

func TestCompanyName(t *testing.T) {
	for in, want := range map[string]string{
		"Acme GmbH": "Acme", "Acme Labs GmbH & Co. KG": "Acme Labs", "Contoso, Inc.": "Contoso", "Fabrikam SE": "Fabrikam", "Litware B.V.": "Litware", "Tailspin S.A.R.L.": "Tailspin",
		"Northwind Technologies": "Northwind Technologies", "Gmbh": "Gmbh", "SAGA": "SAGA", "": "", "Vans e.V.": "Vans", "Wingtip AG ": "Wingtip",
	} {
		if got := CompanyName(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
