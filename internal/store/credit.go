package store

import (
	"database/sql"
	"fmt"
	"time"
)

// CreditBatch is one explicit bulk SteamCMD download, independent of task history.
type CreditBatch struct {
	ID       int64  `json:"id"`
	Created  int64  `json:"createdAt"`
	State    string `json:"state"`
	Sessions int    `json:"sessions"`
}

type CreditItem struct {
	BatchID     int64  `json:"batchID"`
	WorkshopID  string `json:"workshopID"`
	InstanceID  string `json:"instanceID"`
	Name        string `json:"name"`
	State       string `json:"state"` // pending, confirming, subscribed, switching, done, retained, failed
	TargetID    string `json:"targetID"`
	Attempts    int    `json:"attempts"`
	NextAttempt int64  `json:"nextAttempt"`
	Result      string `json:"result"`
}

func (i CreditItem) Terminal() bool {
	return i.State == "done" || i.State == "retained" || i.State == "failed"
}

func (s *Store) CreateCreditBatch(at time.Time, items []CreditItem) (int64, error) {
	if len(items) == 0 {
		return 0, nil
	}
	var id int64
	err := s.inTx(func(tx *sql.Tx) error {
		r, err := tx.Exec(`INSERT INTO credit_batch(created_at) VALUES(?)`, at.Unix())
		if err != nil {
			return err
		}
		id, err = r.LastInsertId()
		if err != nil {
			return err
		}
		for _, it := range items {
			if _, err := tx.Exec(`INSERT INTO credit_item(batch_id,workshop_id,instance_id,name) VALUES(?,?,?,?)`, id, it.WorkshopID, it.InstanceID, it.Name); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

func (s *Store) CreditBatches(state string) ([]CreditBatch, error) {
	rows, err := s.DB.Query(`SELECT id,created_at,state,sessions FROM credit_batch WHERE (?='' OR state=?) ORDER BY id`, state, state)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CreditBatch{}
	for rows.Next() {
		var b CreditBatch
		if err := rows.Scan(&b.ID, &b.Created, &b.State, &b.Sessions); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) CreditItems(batchID int64) ([]CreditItem, error) {
	rows, err := s.DB.Query(`SELECT batch_id,workshop_id,instance_id,name,state,target_id,attempts,next_attempt,result FROM credit_item WHERE batch_id=? ORDER BY workshop_id`, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CreditItem{}
	for rows.Next() {
		var i CreditItem
		if err := rows.Scan(&i.BatchID, &i.WorkshopID, &i.InstanceID, &i.Name, &i.State, &i.TargetID, &i.Attempts, &i.NextAttempt, &i.Result); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

func (s *Store) SaveCreditItem(i CreditItem) error {
	_, err := s.DB.Exec(`UPDATE credit_item SET state=?,target_id=?,attempts=?,next_attempt=?,result=? WHERE batch_id=? AND workshop_id=?`, i.State, i.TargetID, i.Attempts, i.NextAttempt, i.Result, i.BatchID, i.WorkshopID)
	return err
}

// BeginHandoff reserves a direct transfer before the external call. A direct handoff
// must not answer a whole existing batch or revive a previous failed request.
func (s *Store) BeginHandoff(at time.Time, item CreditItem, subscribed bool) (CreditItem, error) {
	err := s.inTx(func(tx *sql.Tx) error {
		r, err := tx.Exec(`INSERT INTO credit_batch(created_at,state)
 SELECT ?, 'replacing' WHERE NOT EXISTS
 (SELECT 1 FROM credit_item i JOIN credit_batch b ON b.id=i.batch_id
 WHERE i.workshop_id=? AND b.state='replacing' AND i.state NOT IN ('done','retained','failed'))`, at.Unix(), item.WorkshopID)
		if err != nil {
			return err
		}
		n, err := r.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("a Steam handoff is already in progress for %s", item.WorkshopID)
		}
		item.BatchID, err = r.LastInsertId()
		if err != nil {
			return err
		}
		item.State = "confirming"
		if subscribed {
			item.State = "subscribed"
		}
		_, err = tx.Exec(`INSERT INTO credit_item(batch_id,workshop_id,instance_id,name,state,result) VALUES(?,?,?,?,?,?)`, item.BatchID, item.WorkshopID, item.InstanceID, item.Name, item.State, item.Result)
		return err
	})
	return item, err
}

// QueueHandoffs accepts direct transfers that still have to subscribe: one batch for the
// credit worker, which sends each request once. Items another transfer has under way are
// left to it.
func (s *Store) QueueHandoffs(at time.Time, items []CreditItem) error {
	return s.inTx(func(tx *sql.Tx) error {
		var batch int64
		for _, it := range items {
			var busy bool
			if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM credit_item i JOIN credit_batch b ON b.id=i.batch_id
 WHERE i.workshop_id=? AND b.state='replacing' AND i.state NOT IN ('done','retained','failed'))`, it.WorkshopID).Scan(&busy); err != nil {
				return err
			}
			if busy {
				continue
			}
			if batch == 0 {
				r, err := tx.Exec(`INSERT INTO credit_batch(created_at,state) VALUES(?,'replacing')`, at.Unix())
				if err != nil {
					return err
				}
				if batch, err = r.LastInsertId(); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(`INSERT INTO credit_item(batch_id,workshop_id,instance_id,name) VALUES(?,?,?,?)`, batch, it.WorkshopID, it.InstanceID, it.Name); err != nil {
				return err
			}
		}
		return nil
	})
}

// AnsweredByQueue closes prompts the Steam switch queue answered, item by item, in
// transfers of their own.
func (s *Store) AnsweredByQueue(ids []int64) error {
	return s.inTx(func(tx *sql.Tx) error {
		for _, id := range ids {
			if _, err := tx.Exec(`UPDATE credit_batch SET state='done' WHERE id=? AND state='prompt'`, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// CountCreditSession is atomic and idempotent, even across connections. Call only with
// the exact SteamCMD instances enabled by a successfully started game.
func (s *Store) CountCreditSession(launchID int64, instances []string) error {
	return s.inTx(func(tx *sql.Tx) error {
		var counting bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM credit_batch WHERE state='counting')`).Scan(&counting); err != nil {
			return err
		}
		if !counting {
			return nil
		}
		for _, id := range instances {
			if _, err := tx.Exec(`INSERT OR IGNORE INTO credit_session(batch_id,launch_id,environment_id,started_at)
    SELECT b.id,l.id,l.environment_id,l.started_at FROM credit_batch b JOIN credit_item i ON i.batch_id=b.id
    JOIN launch l ON l.id=?
    JOIN instance m ON m.id=i.instance_id JOIN source src ON src.id=m.source_id
    WHERE b.state='counting' AND i.instance_id=? AND src.kind='steamcmd' AND src.status='ok' AND m.status='live'`, launchID, id); err != nil {
				return err
			}
		}
		_, err := tx.Exec(`UPDATE credit_batch SET sessions=(SELECT count(*) FROM credit_session s WHERE s.batch_id=credit_batch.id),
   state=CASE WHEN (SELECT count(*) FROM credit_session s WHERE s.batch_id=credit_batch.id)>=3 THEN 'prompt' ELSE 'counting' END WHERE state='counting'`)
		return err
	})
}

// AnswerCredit validates the whole answer before changing anything. Repeated answers
// are idempotent; a dismissal can never be reversed by a stale browser response.
func (s *Store) AnswerCredit(ids []int64, replace bool) error {
	if len(ids) == 0 {
		return fmt.Errorf("choose at least one credit batch")
	}
	state := "dismissed"
	if replace {
		state = "replacing"
	}
	return s.inTx(func(tx *sql.Tx) error {
		for _, id := range ids {
			var current string
			if err := tx.QueryRow(`SELECT state FROM credit_batch WHERE id=?`, id).Scan(&current); err != nil {
				return fmt.Errorf("credit batch %d: %w", id, err)
			}
			if current != "prompt" && current != state && !(replace && current == "done") {
				return fmt.Errorf("credit batch %d cannot answer in state %s", id, current)
			}
		}
		for _, id := range ids {
			if _, err := tx.Exec(`UPDATE credit_batch SET state=? WHERE id=? AND state='prompt'`, state, id); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) FinishCreditBatches() error {
	_, err := s.DB.Exec(`UPDATE credit_batch SET state='done' WHERE state='replacing' AND NOT EXISTS
  (SELECT 1 FROM credit_item i WHERE i.batch_id=credit_batch.id AND i.state NOT IN ('done','retained','failed'))`)
	return err
}

type CreditDeployment struct {
	EnvID                                  string
	PlanID                                 int64
	GameID, UserDataRoot, RootKey, EnvName string
}

func (s *Store) AddCreditDeployment(i CreditItem, envID string, planID int64) error {
	e, err := s.EnvByID(envID)
	if err != nil {
		return err
	}
	if e == nil {
		return fmt.Errorf("deployment environment %s not found", envID)
	}
	_, err = s.DB.Exec(`INSERT OR IGNORE INTO credit_deployment(batch_id,workshop_id,environment_id,plan_id,game_id,user_data_root,root_key,env_name) VALUES(?,?,?,?,?,?,?,?)`, i.BatchID, i.WorkshopID, envID, planID, e.GameID, e.UserDataRoot, UserDataKey(directoryCanonical(e.UserDataRoot)), e.Name)
	return err
}
func (s *Store) CreditDeployments(i CreditItem) ([]CreditDeployment, error) {
	rows, err := s.DB.Query(`SELECT environment_id,plan_id,game_id,user_data_root,root_key,env_name FROM credit_deployment WHERE batch_id=? AND workshop_id=? AND done=0 ORDER BY environment_id`, i.BatchID, i.WorkshopID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CreditDeployment
	for rows.Next() {
		var d CreditDeployment
		if err := rows.Scan(&d.EnvID, &d.PlanID, &d.GameID, &d.UserDataRoot, &d.RootKey, &d.EnvName); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}
func (s *Store) FinishCreditDeployment(i CreditItem, envID string) error {
	_, err := s.DB.Exec(`UPDATE credit_deployment SET done=1 WHERE batch_id=? AND workshop_id=? AND environment_id=?`, i.BatchID, i.WorkshopID, envID)
	return err
}

func (s *Store) FinishCreditRoot(i CreditItem, key string) error {
	_, err := s.DB.Exec(`UPDATE credit_deployment SET done=1 WHERE batch_id=? AND workshop_id=? AND root_key=?`, i.BatchID, i.WorkshopID, key)
	return err
}

func upgradeCreditRoots(tx *sql.Tx, report func(done, total int64)) error {
	rows, err := tx.Query(`SELECT d.batch_id,d.workshop_id,d.environment_id,d.plan_id,d.done,coalesce(e.game_id,''),coalesce(e.user_data_root,''),coalesce(e.name,'') FROM credit_deployment d LEFT JOIN environment e ON e.id=d.environment_id`)
	if err != nil {
		return err
	}
	type deployment struct {
		batch, plan                     int64
		workshop, env, game, root, name string
		done                            int
	}
	var ds []deployment
	for rows.Next() {
		var d deployment
		if err := rows.Scan(&d.batch, &d.workshop, &d.env, &d.plan, &d.done, &d.game, &d.root, &d.name); err != nil {
			rows.Close()
			return err
		}
		ds = append(ds, d)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE TABLE credit_deployment_new(
 batch_id INTEGER NOT NULL, workshop_id TEXT NOT NULL, environment_id TEXT NOT NULL,
 plan_id INTEGER NOT NULL, done INTEGER NOT NULL DEFAULT 0,
 game_id TEXT NOT NULL, user_data_root TEXT NOT NULL, root_key TEXT NOT NULL, env_name TEXT NOT NULL,
 PRIMARY KEY(batch_id,workshop_id,root_key), FOREIGN KEY(batch_id,workshop_id) REFERENCES credit_item(batch_id,workshop_id));`); err != nil {
		return err
	}
	for _, d := range ds {
		key := UserDataKey(directoryCanonical(d.root))
		if d.root == "" {
			key = "unresolved:" + d.env
		}
		if _, err := tx.Exec(`INSERT INTO credit_deployment_new VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT(batch_id,workshop_id,root_key) DO UPDATE SET done=min(done,excluded.done)`, d.batch, d.workshop, d.env, d.plan, d.done, d.game, d.root, key, d.name); err != nil {
			return err
		}
	}
	_, err = tx.Exec(`DROP TABLE credit_deployment; ALTER TABLE credit_deployment_new RENAME TO credit_deployment;`)
	return err
}
