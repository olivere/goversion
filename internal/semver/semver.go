// Package semver parses and compares Go release versions of the form
// "goX.Y", "goX.Y.Z", or "goX.Y[.Z]<pre>" (e.g. "go1.24rc1", "go1.24beta1").
//
// It intentionally implements only what goversion needs; it is not a general
// semver library.
package semver

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Version represents a parsed Go release version.
//
// Pre is empty for final releases and holds the suffix (e.g. "rc1", "beta1")
// for pre-releases. A non-empty Pre always sorts before the same Major.Minor
// with an empty Pre, matching how the Go team ships releases.
type Version struct {
	Major, Minor, Patch int
	Pre                 string
}

// ErrInvalid is returned by Parse for inputs it cannot interpret.
var ErrInvalid = errors.New("semver: invalid version")

// Parse parses a Go release version string.
//
// Accepted forms:
//
//	go1.24
//	go1.24.2
//	go1.24rc1
//	go1.24beta1
//	go1.24.0rc1
func Parse(s string) (Version, error) {
	rest, ok := strings.CutPrefix(s, "go")
	if !ok || rest == "" {
		return Version{}, fmt.Errorf("%w: %q", ErrInvalid, s)
	}

	// Split off the optional pre-release suffix: the first run of
	// non-digit/non-dot characters starts the pre-release segment.
	pre := ""
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		if (c < '0' || c > '9') && c != '.' {
			pre = rest[i:]
			rest = rest[:i]
			break
		}
	}

	parts := strings.Split(rest, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return Version{}, fmt.Errorf("%w: %q", ErrInvalid, s)
	}

	v := Version{Pre: pre}
	nums := []*int{&v.Major, &v.Minor, &v.Patch}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return Version{}, fmt.Errorf("%w: %q", ErrInvalid, s)
		}
		*nums[i] = n
	}
	return v, nil
}

// Less reports whether v sorts before o.
//
// Comparison is by Major, Minor, Patch (numerically), then by Pre: a
// non-empty Pre is older than an empty Pre at the same Major.Minor.Patch,
// and two non-empty Pres compare lexicographically (sufficient for the
// "rc1" < "rc2" and "beta1" < "rc1" cases that occur in practice).
func (v Version) Less(o Version) bool {
	switch {
	case v.Major != o.Major:
		return v.Major < o.Major
	case v.Minor != o.Minor:
		return v.Minor < o.Minor
	case v.Patch != o.Patch:
		return v.Patch < o.Patch
	case v.Pre == o.Pre:
		return false
	case v.Pre == "":
		return false // final > any pre-release
	case o.Pre == "":
		return true // any pre-release < final
	default:
		return v.Pre < o.Pre
	}
}

// String renders the version back to its canonical "goX.Y[.Z][pre]" form.
func (v Version) String() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "go%d.%d", v.Major, v.Minor)
	if v.Patch != 0 {
		fmt.Fprintf(&sb, ".%d", v.Patch)
	}
	sb.WriteString(v.Pre)
	return sb.String()
}
