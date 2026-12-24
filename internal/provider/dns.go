package provider

import (
	"net/netip"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// These rules mirror the Valgrid API's, so a configuration that the API
// would refuse fails at plan time and equal spellings compare equal.

const (
	maxLabelLength         = 63
	maxDomainNameLength    = 253
	maxRecordContentLength = 2048
	maxRecordsPerRRSet     = 100
	maxTTL                 = 2147483647
	apexName               = "@"
)

var recordTypes = []string{"A", "AAAA", "CAA", "CNAME", "HTTPS", "MX", "NS", "PTR", "SRV", "SSHFP", "SVCB", "TLSA", "TXT"}

func isLabel(label string, allowUnderscore bool) bool {
	if label == "" || len(label) > maxLabelLength || label[0] == '-' || label[len(label)-1] == '-' {
		return false
	}
	for i := 0; i < len(label); i++ {
		character := label[i]
		switch {
		case character >= 'a' && character <= 'z', character >= '0' && character <= '9', character == '-':
		case character == '_' && allowUnderscore:
		default:
			return false
		}
	}
	return true
}

func isDomainName(name string, allowUnderscore bool) bool {
	if name == "" || len(name) > maxDomainNameLength {
		return false
	}
	for label := range strings.SplitSeq(name, ".") {
		if !isLabel(label, allowUnderscore) {
			return false
		}
	}
	return true
}

// normalizeDomainName lower-cases name, trims it and removes one trailing
// dot, as the API stores zone names and SOA names.
func normalizeDomainName(name string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), ".")
}

// validZoneName reports whether name is a valid zone name in any spelling.
func validZoneName(name string) bool {
	return isDomainName(normalizeDomainName(name), false)
}

// validHostmaster reports whether name is a valid SOA hostmaster mailbox.
func validHostmaster(name string) bool {
	return isDomainName(normalizeDomainName(name), true)
}

// normalizeRRSetName lower-cases and trims a name relative to the zone; ""
// and "@" both mean the apex.
func normalizeRRSetName(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return apexName
	}
	return name
}

// validRRSetName reports whether name is a valid name relative to a zone. A
// leading "*" label makes a wildcard. Absolute names (with a trailing dot)
// are refused so that names in state always match the API's.
func validRRSetName(name string) bool {
	name = normalizeRRSetName(name)
	if name == apexName {
		return true
	}
	if strings.HasSuffix(name, ".") || len(name) > maxDomainNameLength {
		return false
	}
	for i, label := range strings.Split(name, ".") {
		if i == 0 && label == "*" {
			continue
		}
		if !isLabel(label, true) {
			return false
		}
	}
	return true
}

func normalizeTargetName(target string, allowRoot bool) (string, bool) {
	target = strings.ToLower(target)
	if target == "." {
		return target, allowRoot
	}
	return target, isDomainName(strings.TrimSuffix(target, "."), true)
}

func normalizeUint16(value string) (string, bool) {
	number, err := strconv.ParseUint(value, 10, 16)
	if err != nil {
		return "", false
	}
	return strconv.FormatUint(number, 10), true
}

func isStorableText(value string) bool {
	if !utf8.ValidString(value) {
		return false
	}
	for _, character := range value {
		if unicode.IsControl(character) {
			return false
		}
	}
	return true
}

// canonicalRecord returns record content in the API's canonical form for an
// RRSet of recordType (upper case), and false when the API would refuse it.
func canonicalRecord(recordType, content string) (string, bool) {
	content = strings.TrimSpace(content)
	if content == "" || len(content) > maxRecordContentLength || !isStorableText(content) {
		return "", false
	}
	fields := strings.Fields(content)
	switch recordType {
	case "A":
		address, err := netip.ParseAddr(content)
		if err != nil || !address.Is4() {
			return "", false
		}
		return address.String(), true
	case "AAAA":
		address, err := netip.ParseAddr(content)
		if err != nil || !address.Is6() || address.Zone() != "" {
			return "", false
		}
		return address.String(), true
	case "CNAME", "NS", "PTR":
		if len(fields) != 1 {
			return "", false
		}
		return normalizeTargetName(fields[0], false)
	case "MX":
		if len(fields) != 2 {
			return "", false
		}
		preference, ok := normalizeUint16(fields[0])
		if !ok {
			return "", false
		}
		exchange, ok := normalizeTargetName(fields[1], true)
		return preference + " " + exchange, ok
	case "SRV":
		if len(fields) != 4 {
			return "", false
		}
		normalized := make([]string, 0, 4)
		for _, field := range fields[:3] {
			number, ok := normalizeUint16(field)
			if !ok {
				return "", false
			}
			normalized = append(normalized, number)
		}
		target, ok := normalizeTargetName(fields[3], true)
		return strings.Join(append(normalized, target), " "), ok
	case "CAA":
		if len(fields) < 3 {
			return "", false
		}
		flags, err := strconv.ParseUint(fields[0], 10, 8)
		if err != nil {
			return "", false
		}
		tag := strings.ToLower(fields[1])
		if !isLabel(tag, false) || strings.Contains(tag, "-") {
			return "", false
		}
		value := strings.TrimSpace(content[len(fields[0]):])
		value = strings.TrimSpace(value[len(fields[1]):])
		return strconv.FormatUint(flags, 10) + " " + tag + " " + value, true
	case "SSHFP":
		return canonicalSSHFP(fields)
	case "HTTPS", "SVCB":
		return canonicalSVCB(fields)
	case "TLSA":
		return canonicalTLSA(fields)
	case "TXT":
		content = unquoteTXT(content)
		return content, content != "" && isStorableText(content)
	default:
		return "", false
	}
}

// recordExample returns an example of valid content for recordType, for
// error messages.
func recordExample(recordType string) string {
	switch recordType {
	case "A":
		return `"192.0.2.10"`
	case "AAAA":
		return `"2001:db8::10"`
	case "CNAME", "NS", "PTR":
		return `"host.example.internal."`
	case "MX":
		return `"10 mail.example.internal."`
	case "SRV":
		return `"10 5 5060 sip.example.internal."`
	case "CAA":
		return `"0 issue \"letsencrypt.org\""`
	case "SSHFP":
		return `"4 2 9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"`
	case "HTTPS":
		return `"1 . alpn=h2,h3"`
	case "SVCB":
		return `"1 dns.example.internal. alpn=dot port=853"`
	case "TLSA":
		return `"3 1 1 9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"`
	default:
		return `"v=spf1 -all"`
	}
}

// sshfpFingerprintLengths holds the hexadecimal length of SHA-1 (1) and
// SHA-256 (2) SSHFP fingerprints.
var sshfpFingerprintLengths = map[uint64]int{1: 40, 2: 64}

// canonicalSSHFP returns SSHFP content (algorithm type fingerprint) with the
// fingerprint joined and in lower case, as the API stores it.
func canonicalSSHFP(fields []string) (string, bool) {
	if len(fields) < 3 {
		return "", false
	}
	algorithm, err := strconv.ParseUint(fields[0], 10, 8)
	if err != nil {
		return "", false
	}
	fingerprintType, err := strconv.ParseUint(fields[1], 10, 8)
	if err != nil {
		return "", false
	}
	fingerprint := strings.ToLower(strings.Join(fields[2:], ""))
	if len(fingerprint)%2 != 0 || strings.Trim(fingerprint, "0123456789abcdef") != "" {
		return "", false
	}
	if length, known := sshfpFingerprintLengths[fingerprintType]; known && len(fingerprint) != length {
		return "", false
	}
	return strconv.FormatUint(algorithm, 10) + " " + strconv.FormatUint(fingerprintType, 10) + " " + fingerprint, true
}

// unquoteTXT reads TXT content written as in a zone file, one or more quoted
// strings such as "v=spf1 -all", and returns their text joined, without the
// quotes: \X becomes X and \DDD the byte with that decimal value. Content
// that isn't written that way is returned as it is.
func unquoteTXT(content string) string {
	rest := strings.TrimSpace(content)
	if rest == "" {
		return content
	}
	var text strings.Builder
	for rest != "" {
		if rest[0] != '"' {
			return content
		}
		end := 1
		for ; end < len(rest) && rest[end] != '"'; end++ {
			if rest[end] != '\\' {
				text.WriteByte(rest[end])
				continue
			}
			if end+1 == len(rest) {
				return content
			}
			if end+3 < len(rest) {
				if value, err := strconv.ParseUint(rest[end+1:end+4], 10, 8); err == nil {
					text.WriteByte(byte(value))
					end += 3
					continue
				}
			}
			end++
			text.WriteByte(rest[end])
		}
		if end >= len(rest) {
			return content
		}
		rest = strings.TrimLeft(rest[end+1:], " \t")
	}
	return text.String()
}

// tlsaDigestLengths holds the hexadecimal length of SHA-256 (1) and SHA-512
// (2) TLSA data.
var tlsaDigestLengths = map[uint64]int{1: 64, 2: 128}

// canonicalTLSA returns TLSA content (usage selector matching-type data) with
// the data joined and in lower case, as the API stores it.
func canonicalTLSA(fields []string) (string, bool) {
	if len(fields) < 4 {
		return "", false
	}
	numbers := make([]uint64, 3)
	for i, field := range fields[:3] {
		number, err := strconv.ParseUint(field, 10, 8)
		if err != nil {
			return "", false
		}
		numbers[i] = number
	}
	data := strings.ToLower(strings.Join(fields[3:], ""))
	if len(data)%2 != 0 || strings.Trim(data, "0123456789abcdef") != "" {
		return "", false
	}
	if length, known := tlsaDigestLengths[numbers[2]]; known && len(data) != length {
		return "", false
	}
	return strconv.FormatUint(numbers[0], 10) + " " + strconv.FormatUint(numbers[1], 10) + " " + strconv.FormatUint(numbers[2], 10) + " " + data, true
}
