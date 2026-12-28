package api

import (
	"database/sql"
	"errors"
	"gateway560/internal/core"
)

// The root menu runs this as the web service user with the web server stopped.
func TerminalAdmin(op, value string) (string, error) {
	db, err := sql.Open("sqlite", "file:"+core.Web+"/gateway.db?mode=rw")
	if err != nil {
		return "", err
	}
	defer db.Close()
	return terminalAdmin(db, op, value)
}

func terminalAdmin(db *sql.DB, op, value string) (string, error) {
	var name string
	if db.QueryRow("SELECT name FROM users WHERE role='admin'").Scan(&name) != nil {
		return "", errors.New("请先在网页完成初始化")
	}
	var err error
	switch op {
	case "show":
		return name, nil
	case "rename":
		if !accountName.MatchString(value) {
			return "", errors.New("用户名需为 2–32 位字母、数字、点、下划线或短横线")
		}
		_, err = db.Exec("UPDATE users SET name=? WHERE name=? AND role='admin'", value, name)
	case "password":
		if !validAccountPassword(value) {
			return "", errors.New("新密码不符合要求，至少 8 个字符")
		}
		salt := core.Token()
		_, err = db.Exec("UPDATE users SET salt=?,hash=? WHERE name=? AND role='admin'", salt, key(value, salt), name)
	default:
		return "", core.Invalid
	}
	if err != nil {
		return "", errors.New("修改失败，请检查用户名占用或数据库状态")
	}
	db.Exec("INSERT INTO audit(ts,actor,action,result) VALUES(unixepoch(),'terminal',?,200)", "users/"+op)
	return "管理员信息已更新，请重新登录", nil
}
