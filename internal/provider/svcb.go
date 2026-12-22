package provider

// These rules mirror normalizeSVCB in the Valgrid API
// (src/internal/service/svcb.go), so equal spellings compare equal.

import (
	"encoding/base64"
	"net/netip"
	"slices"
	"strconv"
	"strings"
)

// Numbers of the SvcParamKeys that have a name: RFC 9460 (mandatory to
// ipv6hint), RFC 9461 (dohpath) and RFC 9540 (ohttp).
const (
	svcParamMandatory     uint16 = 0
	svcParamALPN          uint16 = 1
	svcParamNoDefaultALPN uint16 = 2
	svcParamPort          uint16 = 3
	svcParamIPv4Hint      uint16 = 4
	svcParamECH           uint16 = 5
	svcParamIPv6Hint      uint16 = 6
	svcParamDoHPath       uint16 = 7
	svcParamOHTTP         uint16 = 8
	// svcParamInvalidKey is reserved and never valid (RFC 9460, section 14.3.2).
	svcParamInvalidKey uint16 = 65535
)

// svcParamKeyNames holds the names of the named SvcParamKeys, by number.
var svcParamKeyNames = []string{"mandatory", "alpn", "no-default-alpn", "port", "ipv4hint", "ech", "ipv6hint", "dohpath", "ohttp"}

// svcParamKeyName returns the presentation name of key: its name when it has
// one, and keyNNNNN otherwise.
func svcParamKeyName(key uint16) string {
	if int(key) < len(svcParamKeyNames) {
		return svcParamKeyNames[key]
	}
	return "key" + strconv.FormatUint(uint64(key), 10)
}

// parseSvcParamKey parses a SvcParamKey written as its name or as keyNNNNN,
// in lower case.
func parseSvcParamKey(name string) (uint16, bool) {
	if index := slices.Index(svcParamKeyNames, name); index >= 0 {
		return uint16(index), true
	}
	digits, isNumbered := strings.CutPrefix(name, "key")
	if !isNumbered || digits == "" || strings.Trim(digits, "0123456789") != "" {
		return 0, false
	}
	key, err := strconv.ParseUint(digits, 10, 16)
	if err != nil || uint16(key) == svcParamInvalidKey {
		return 0, false
	}
	return uint16(key), true
}

// isPlainSvcParamText reports whether value is printable ASCII without
// spaces, quotes or backslashes, so it can be written unquoted in a zone file.
func isPlainSvcParamText(value string) bool {
	for i := 0; i < len(value); i++ {
		if value[i] <= ' ' || value[i] > '~' || value[i] == '"' || value[i] == '\\' {
			return false
		}
	}
	return true
}

// canonicalSVCB validates SVCB or HTTPS content (RFC 9460), "priority target
// params", and returns it with the target in lower case and the parameters
// as key=value, sorted by key number, so equal records compare equal.
// Priority 0 (alias mode) takes no parameters. A parameter value may be
// quoted, but escapes (backslashes) are not accepted, nor are characters
// that zone files treat specially. Known keys get their values checked:
// mandatory lists keys that are present, alpn lists protocol IDs,
// no-default-alpn (which needs alpn) and ohttp take no value, port is a
// number, ipv4hint and ipv6hint list addresses, ech is base64 and dohpath is
// a path with the dns variable.
func canonicalSVCB(fields []string) (string, bool) {
	if len(fields) < 2 {
		return "", false
	}
	priority, ok := normalizeUint16(fields[0])
	if !ok {
		return "", false
	}
	target, ok := normalizeTargetName(fields[1], true)
	if !ok {
		return "", false
	}
	if priority == "0" {
		if len(fields) > 2 {
			return "", false
		}
		return priority + " " + target, true
	}
	values := make(map[uint16]string, len(fields)-2)
	for _, param := range fields[2:] {
		if strings.ContainsAny(param, `\;()`) {
			return "", false
		}
		keyName, value, hasValue := strings.Cut(param, "=")
		key, ok := parseSvcParamKey(strings.ToLower(keyName))
		if !ok {
			return "", false
		}
		if _, duplicate := values[key]; duplicate {
			return "", false
		}
		if hasValue {
			if value, ok = unquoteSvcParamValue(value); !ok {
				return "", false
			}
		}
		if value, ok = canonicalSvcParamValue(key, value); !ok {
			return "", false
		}
		values[key] = value
	}
	if _, hasNoDefaultALPN := values[svcParamNoDefaultALPN]; hasNoDefaultALPN {
		if _, hasALPN := values[svcParamALPN]; !hasALPN {
			return "", false
		}
	}
	if mandatory, hasMandatory := values[svcParamMandatory]; hasMandatory {
		for name := range strings.SplitSeq(mandatory, ",") {
			key, _ := parseSvcParamKey(name)
			if _, present := values[key]; !present {
				return "", false
			}
		}
	}
	keys := make([]uint16, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	normalized := []string{priority, target}
	for _, key := range keys {
		if values[key] == "" {
			normalized = append(normalized, svcParamKeyName(key))
			continue
		}
		normalized = append(normalized, svcParamKeyName(key)+"="+values[key])
	}
	return strings.Join(normalized, " "), true
}

// unquoteSvcParamValue removes the quotes around a parameter value, and
// reports false when a quote is left inside it.
func unquoteSvcParamValue(value string) (string, bool) {
	if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
		value = value[1 : len(value)-1]
	}
	return value, !strings.Contains(value, `"`)
}

// canonicalSvcParamValue validates the value of key and returns it in
// canonical form. An empty value (key or key="") is valid only for keys that
// take none and for keys without a name. An empty result means the key is
// written without a value.
func canonicalSvcParamValue(key uint16, value string) (string, bool) {
	if !isPlainSvcParamText(value) {
		return "", false
	}
	switch key {
	case svcParamNoDefaultALPN, svcParamOHTTP:
		// These keys take no value; key="" means the same.
		return "", value == ""
	}
	if value == "" {
		// Only keys without a name may have an empty value.
		return "", int(key) >= len(svcParamKeyNames)
	}
	items := strings.Split(value, ",")
	switch key {
	case svcParamMandatory:
		mandatory := make([]uint16, 0, len(items))
		for _, item := range items {
			listed, ok := parseSvcParamKey(strings.ToLower(item))
			if !ok || listed == svcParamMandatory || slices.Contains(mandatory, listed) {
				return "", false
			}
			mandatory = append(mandatory, listed)
		}
		slices.Sort(mandatory)
		names := make([]string, len(mandatory))
		for i, listed := range mandatory {
			names[i] = svcParamKeyName(listed)
		}
		return strings.Join(names, ","), true
	case svcParamALPN:
		for _, item := range items {
			if item == "" || len(item) > 255 {
				return "", false
			}
		}
		return value, true
	case svcParamPort:
		return normalizeUint16(value)
	case svcParamIPv4Hint, svcParamIPv6Hint:
		addresses := make([]string, len(items))
		for i, item := range items {
			address, err := netip.ParseAddr(item)
			if err != nil || address.Zone() != "" || address.Is4In6() || address.Is4() != (key == svcParamIPv4Hint) {
				return "", false
			}
			addresses[i] = address.String()
		}
		return strings.Join(addresses, ","), true
	case svcParamECH:
		config, err := base64.StdEncoding.DecodeString(value)
		if err != nil || len(config) == 0 {
			return "", false
		}
		return base64.StdEncoding.EncodeToString(config), true
	case svcParamDoHPath:
		// RFC 9461: a relative URI template with the dns variable.
		return value, strings.HasPrefix(value, "/") && (strings.Contains(value, "{?dns}") || strings.Contains(value, "{&dns}"))
	default:
		return value, true
	}
}
