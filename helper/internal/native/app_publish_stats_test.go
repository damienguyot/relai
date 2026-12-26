package native

import "testing"

func TestAppPublishStatsInactiveByDefault(t *testing.T) {
	a := New(Options{})
	defer a.Close()
	if st := a.PublishStats(); st.Active {
		t.Fatalf("publish stats actif sans publication: %+v", st)
	}
}
