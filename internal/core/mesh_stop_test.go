package core

import "testing"

type stopAdapter struct{ MeshStatus }

func (a stopAdapter) Status() (MeshStatus, error) { return a.MeshStatus, nil }
func (a stopAdapter) Set(Settings) error          { return Invalid }

func TestStopMeshCascade(t *testing.T) {
	for _, op := range []string{"mesh/disconnect", "mesh/logout"} {
		t.Run(op, func(t *testing.T) {
			j := Journal{Network: Settings{Enabled: true}, Proxy: Settings{Enabled: true}, Link: Settings{Enabled: true}, Mesh: Settings{Kind: "mesh", Exit: true, Routes: []string{"192.168.1.0/24"}, AcceptRoutes: true}}
			ts := stopAdapter{MeshStatus{Managed: true, BackendState: "Running", Settings: &j.Mesh}}
			q := Request{Op: op, Confirm: op}
			called := false
			action := func(r Request) (any, error) {
				if r.Op != op || j.Link.Enabled || needsMesh(j.Mesh) || j.Mesh.AcceptRoutes || !j.Network.Enabled || !j.Proxy.Enabled {
					t.Fatal("bad cleanup order")
				}
				called = true
				return true, nil
			}
			if _, err := j.stopMesh(q, ts, func() error { return Conflict }, action); err != Conflict || called {
				t.Fatal("continued after failure")
			}
			_, err := j.stopMesh(q, ts, func() error {
				j.Change.After = Settings{Kind: "mesh"}
				if j.candidateLink().Enabled || !j.Link.Enabled {
					t.Fatal("preview mutated committed link")
				}
				j.commitMesh()
				return nil
			}, action)
			if err != nil || !called {
				t.Fatal(err)
			}
		})
	}
}

func TestMeshExitOnly(t *testing.T) {
	j := Journal{Link: Settings{Enabled: true}}
	j.Change.After = Settings{Kind: "mesh", Exit: true}
	if !j.candidateLink().Enabled {
		t.Fatal("exit still active")
	}
	j.Change.After = Settings{Kind: "mesh", Routes: []string{"192.168.1.0/24"}, AcceptDNS: true}
	j.commitMesh()
	if j.Link.Enabled || len(j.Mesh.Routes) != 1 || !j.Mesh.AcceptDNS {
		t.Fatal("lost independent settings")
	}
}
func TestStopMeshRequiresConfirmation(t *testing.T) {
	j := Journal{}
	if _, err := j.stopMesh(Request{Op: "mesh/logout"}, nil, nil, nil); err != Invalid {
		t.Fatal(err)
	}
	j.Change.Status = "awaiting_confirm"
	if _, err := j.stopMesh(Request{Op: "mesh/logout", Confirm: "mesh/logout"}, nil, nil, nil); err != Conflict {
		t.Fatal(err)
	}
}
