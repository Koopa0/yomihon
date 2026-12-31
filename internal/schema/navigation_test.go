package schema

import (
	"strings"
	"testing"
)

func TestNavigationRoles(t *testing.T) {
	t.Parallel()
	contract := decode(t, validContract)
	roles := contract.NavigationRoles()
	if !roles.IsPathType("study-path") || !roles.IsMapType("moc") || !roles.IsLessonType("lec\u0327on") || roles.AnswerType() != "thought" {
		t.Error("a type lost the role the contract gave it")
	}
	if roles.IsPathType("moc") || roles.IsMapType("note") || roles.IsLessonType("lesson") {
		t.Error("a type has a role the contract did not give it")
	}
	if name, declared := contract.LessonType(); name != "le\u00e7on" || !declared {
		t.Errorf("LessonType() = %q, %t", name, declared)
	}
	if !CaptureAuthority(contract, contract.Governance()).IsLessonType("lec\u0327on") {
		t.Error("Authority.IsLessonType() misses the lesson type written decomposed")
	}

	plain := decode(t, "[types.lesson]\n[types.thought]\nfields = [\"based_on\"]\n")
	roles = plain.NavigationRoles()
	if !roles.Claim().Trustworthy() || roles.IsLessonType("lesson") || roles.AnswerType() != "" {
		t.Error("a type's name gave it a role its contract does not state")
	}
	if name, declared := plain.LessonType(); name != "lesson" || declared {
		t.Errorf("LessonType() with no lesson role = %q, %t, want the name it looks for and false", name, declared)
	}
}

// The roles close as a whole, and nothing else of the contract does.
func TestNavigationRolesThatCannotBeHonoured(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, types, first, second string }{
		{"unknown role", "[types.extra]\nrole = \"chapter\"\n", `"extra"`, `"chapter"`},
		{"two lesson types", "[types.module]\nrole = \"lesson\"\nfields = [\"slug\"]\n", "\"le\u00e7on\"", `"module"`},
		{"two thought types", "[types.reflection]\nrole = \"thought\"\nfields = [\"based_on\"]\n", `"thought"`, `"reflection"`},
	} {
		contract := decode(t, edited(t, "[rules]\n", tt.types+"[rules]\n"))
		roles := contract.NavigationRoles()
		if roles.Trustworthy() || roles.IsPathType("study-path") || roles.IsMapType("moc") || roles.IsLessonType("le\u00e7on") || roles.AnswerType() != "" {
			t.Errorf("%s: part of the role set stayed open", tt.name)
		}
		if said := roles.Claim().Diagnostic(); !strings.Contains(said, tt.first) || !strings.Contains(said, tt.second) {
			t.Errorf("%s: Diagnostic() = %q, want %s and %s named", tt.name, said, tt.first, tt.second)
		}
		if !contract.ArtifactPolicy().Available() || !CaptureAuthority(contract, contract.Governance()).IsLessonType("le\u00e7on") {
			t.Errorf("%s: closed the templates or took a unit's reading aids away", tt.name)
		}
	}
}
