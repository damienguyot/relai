package main

import "testing"

func TestRouterPublishStatsActiveAndInactive(t *testing.T) {
	r := newHostRouter(t.TempDir())
	defer r.closeAll()
	if st := r.PublishStats(); st.Active {
		t.Fatalf("routeur sans session active: %+v", st)
	}
	r.setActiveTab(1, "srv", 0xABC)
	if st := r.PublishStats(); st.Active {
		t.Fatalf("session sans publication: %+v", st)
	}
}
