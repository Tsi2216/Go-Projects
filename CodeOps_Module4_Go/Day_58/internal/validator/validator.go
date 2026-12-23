package validator

import (
	"regexp"
	"strings"
)

type Validator struct{ Fields map[string][]string }

func New() *Validator                           { return &Validator{Fields: map[string][]string{}} }
func (v *Validator) Valid() bool                { return len(v.Fields) == 0 }
func (v *Validator) AddError(field, msg string) { v.Fields[field] = append(v.Fields[field], msg) }
func (v *Validator) Check(ok bool, field, msg string) {
	if !ok {
		v.AddError(field, msg)
	}
}
func Matches(s string, re *regexp.Regexp) bool { return re.MatchString(s) }
func In[T comparable](v T, vals ...T) bool {
	for _, x := range vals {
		if v == x {
			return true
		}
	}
	return false
}
func Unique[T comparable](vals []T) bool {
	seen := map[T]bool{}
	for _, v := range vals {
		if seen[v] {
			return false
		}
		seen[v] = true
	}
	return true
}
func NormalizePhone(s string) string { return strings.Join(strings.Fields(strings.TrimSpace(s)), "") }

var PhoneRx = regexp.MustCompile(`^(?:09\d{8}|\+2519\d{8})$`)
