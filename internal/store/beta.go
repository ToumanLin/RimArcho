package store

import "errors"

// SetNetworkChoice serializes enrollment with research withdrawal across the CLI
// and GUI. A later research opt-in must not resurrect a former beta choice.
func (s *Store) SetNetworkChoice(key, value, researchOn, betaOn string) error {
	if key != "network.research" && key != "network.beta" {
		return errors.New("invalid network choice")
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if key == "network.beta" && value == "off" {
		var opted bool
		if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM meta WHERE key='cfg:network.beta' AND value IN (?, 'off:2'))", betaOn).Scan(&opted); err != nil {
			return err
		}
		if opted {
			value = "off:2"
		}
	}
	if _, err = tx.Exec("INSERT INTO meta(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", "cfg:"+key, value); err != nil {
		return err
	}
	if key == "network.beta" && value == betaOn {
		var ok bool
		if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM meta WHERE key='cfg:network.research' AND value=?)", researchOn).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return errors.New("Turn on Improve network stability first.")
		}
	}
	if key == "network.research" && value != researchOn {
		if _, err = tx.Exec("UPDATE meta SET value=CASE WHEN value IN (?, 'off:2') THEN 'off:2' ELSE 'off' END WHERE key='cfg:network.beta'", betaOn); err != nil {
			return err
		}
	}
	return tx.Commit()
}
