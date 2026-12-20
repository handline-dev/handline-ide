package owners

import "testing"

type memKept map[string]string

func (k memKept) Get(ns, name string) (string, bool) { v, ok := k[ns+"/"+name]; return v, ok }
func (k memKept) Put(ns, name, v string) error       { k[ns+"/"+name] = v; return nil }
func (k memKept) Delete(ns, name string) error       { delete(k, ns+"/"+name); return nil }

// The founder key's person is an owner with no role record, and the first one kept stays.
func TestTheFounderKeysPersonIsAnOwnerAndStays(t *testing.T) {
	k := memKept{}
	if Proved(k, "p3") {
		t.Fatal("p3 is an owner with nothing kept")
	}
	if err := KeepFounder(k, "p3"); err != nil {
		t.Fatal(err)
	}
	if err := KeepFounder(k, "p4"); err != nil {
		t.Fatal(err)
	}
	if who, _ := Founder(k); who != "p3" || !Proved(k, "p3") || Proved(k, "p4") {
		t.Fatalf("founder %q", who)
	}
}
