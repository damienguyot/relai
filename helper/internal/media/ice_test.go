package media

import "testing"

func TestNewPeerConnectionAppliesICEServers(t *testing.T) {
	cases := []struct {
		name    string
		servers []ICEServer
		wantErr bool
	}{
		{
			name: "stun et turn avec identifiants",
			servers: []ICEServer{
				{URLs: []string{"stun:stun.example.org:3478"}},
				{URLs: []string{"turn:turn.example.org:3478?transport=tcp"}, Username: "u", Credential: "p"},
			},
		},
		{
			name:    "url invalide refusee",
			servers: []ICEServer{{URLs: []string{"pas-une-url-ice"}}},
			wantErr: true,
		},
		{
			name:    "turn sans identifiants refuse",
			servers: []ICEServer{{URLs: []string{"turn:turn.example.org:3478"}}},
			wantErr: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			servers := tc.servers
			m := New(Options{ICEServers: func() []ICEServer { return servers }, NoNetwork: true})
			pc, err := m.newPeerConnection(nil)
			if tc.wantErr {
				if err == nil {
					_ = pc.Close()
					t.Fatalf("erreur attendue pour %+v", servers)
				}
				return
			}
			if err != nil {
				t.Fatalf("newPeerConnection: %v", err)
			}
			_ = pc.Close()
		})
	}
}
