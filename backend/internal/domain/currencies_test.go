package domain

import (
	"os"
	"regexp"
	"testing"
)

// offeredCurrencies mirrors frontend/src/lib/currencies.ts.
var offeredCurrencies = []string{
	"AED",
	"AFN",
	"ALL",
	"AMD",
	"AOA",
	"ARS",
	"AUD",
	"AWG",
	"AZN",
	"BAM",
	"BBD",
	"BDT",
	"BHD",
	"BIF",
	"BMD",
	"BND",
	"BOB",
	"BRL",
	"BSD",
	"BTN",
	"BWP",
	"BYN",
	"BZD",
	"CAD",
	"CDF",
	"CHF",
	"CLP",
	"CNY",
	"COP",
	"CRC",
	"CUP",
	"CVE",
	"CZK",
	"DJF",
	"DKK",
	"DOP",
	"DZD",
	"EGP",
	"ERN",
	"ETB",
	"EUR",
	"FJD",
	"FKP",
	"GBP",
	"GEL",
	"GHS",
	"GIP",
	"GMD",
	"GNF",
	"GTQ",
	"GYD",
	"HKD",
	"HNL",
	"HTG",
	"HUF",
	"IDR",
	"ILS",
	"INR",
	"IQD",
	"IRR",
	"ISK",
	"JMD",
	"JOD",
	"JPY",
	"KES",
	"KGS",
	"KHR",
	"KMF",
	"KPW",
	"KRW",
	"KWD",
	"KYD",
	"KZT",
	"LAK",
	"LBP",
	"LKR",
	"LRD",
	"LSL",
	"LYD",
	"MAD",
	"MDL",
	"MGA",
	"MKD",
	"MMK",
	"MNT",
	"MOP",
	"MRU",
	"MUR",
	"MVR",
	"MWK",
	"MXN",
	"MYR",
	"MZN",
	"NAD",
	"NGN",
	"NIO",
	"NOK",
	"NPR",
	"NZD",
	"OMR",
	"PAB",
	"PEN",
	"PGK",
	"PHP",
	"PKR",
	"PLN",
	"PYG",
	"QAR",
	"RON",
	"RSD",
	"RUB",
	"RWF",
	"SAR",
	"SBD",
	"SCR",
	"SDG",
	"SEK",
	"SGD",
	"SHP",
	"SLE",
	"SOS",
	"SRD",
	"SSP",
	"STN",
	"SVC",
	"SYP",
	"SZL",
	"THB",
	"TJS",
	"TMT",
	"TND",
	"TOP",
	"TRY",
	"TTD",
	"TWD",
	"TZS",
	"UAH",
	"UGX",
	"USD",
	"UYU",
	"UZS",
	"VES",
	"VND",
	"VUV",
	"WST",
	"XAF",
	"XCD",
	"XCG",
	"XOF",
	"XPF",
	"YER",
	"ZAR",
	"ZMW",
	"ZWG",
}

func TestOfferedCurrenciesAreAcceptedByServer(t *testing.T) {
	for _, code := range offeredCurrencies {
		digits, err := CurrencyDigits(code)
		if err != nil || digits < 0 || digits > 4 {
			t.Errorf("CurrencyDigits(%q) = (%d, %v)", code, digits, err)
		}
	}
}

// When the frontend source is present (local checkout), the Go copy must match it.
func TestOfferedCurrenciesMatchFrontendList(t *testing.T) {
	source, err := os.ReadFile("../../../frontend/src/lib/currencies.ts")
	if err != nil {
		t.Skip("frontend source not available")
	}
	inFrontend := map[string]bool{}
	for _, match := range regexp.MustCompile(`"([A-Z]{3})",`).FindAllStringSubmatch(string(source), -1) {
		inFrontend[match[1]] = true
	}
	inTest := map[string]bool{}
	for _, code := range offeredCurrencies {
		inTest[code] = true
		if !inFrontend[code] {
			t.Errorf("%s is in the Go list but not in currencies.ts", code)
		}
	}
	for code := range inFrontend {
		if !inTest[code] {
			t.Errorf("%s is in currencies.ts but not in the Go list", code)
		}
	}
}
