package core

import "errors"

func (j *Journal) disablesMeshLink() bool {
	return j.Change.After.Kind == "mesh" && !j.Change.After.Exit && j.Link.Enabled
}

func (j *Journal) candidateLink() Settings {
	if j.disablesMeshLink() {
		return Settings{Kind: linkKind}
	}
	if j.Change.After.Kind == linkKind {
		return j.Change.After
	}
	return j.Link
}

func (j *Journal) commitMesh() {
	j.Link = j.candidateLink()
	j.Mesh = j.Change.After
}

// Keep the old link in the journal until both runtime changes pass the
// existing health checks. Recovery can then restore both on timeout.
func (j *Journal) withdrawMesh() error {
	if _, err := j.plan(Request{Expected: j.Revision, Settings: Settings{Kind: "mesh"}}); err != nil {
		return err
	}
	q := Request{Expected: j.Revision, ID: j.Change.ID, Digest: j.Change.Digest, Op: "apply"}
	if _, err := j.change(q); err != nil {
		return err
	}
	q.Op = "confirm"
	if _, err := j.change(q); err != nil {
		if active(j.Change.Status) && j.rollback() != nil {
			return errors.New("撤回组网配置失败，请检查恢复守护")
		}
		return err
	}
	return nil
}

// Called under the journal lock. Commit withdrawal before down/logout:
// an offline or revoked identity cannot be used to restore advertisements.
func (j *Journal) stopMesh(q Request, ts MeshAdapter, withdraw func() error, action func(Request) (any, error)) (any, error) {
	if (q.Op != "mesh/disconnect" && q.Op != "mesh/logout") || q.Confirm != q.Op {
		return nil, Invalid
	}
	if active(j.Change.Status) {
		return nil, Conflict
	}
	st, err := ts.Status()
	if err != nil || !st.Managed || st.Settings == nil {
		return nil, Offline
	}
	cleanup := needsMesh(*st.Settings) || needsMesh(j.Mesh) || j.Link.Enabled || st.Settings.AcceptDNS || st.Settings.AcceptRoutes || j.Mesh.AcceptDNS || j.Mesh.AcceptRoutes
	if cleanup {
		if err = withdraw(); err != nil {
			return nil, err
		}
	}
	result, err := action(q)
	if err != nil && cleanup {
		return nil, errors.New("已撤回子网和出口并关闭联动，组网操作未完成，请重试")
	}
	return result, err
}
