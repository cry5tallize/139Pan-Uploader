package model

const (
	ConfigVersion      = 1
	DefaultUploadLimit = 2
	MinimumUploadLimit = 1
	MaximumUploadLimit = 8
	RootModeReadOnly   = "read-only"
	RootModeReadWrite  = "read-write"
)

type Config struct {
	Version    int               `json:"version"`
	Revision   uint64            `json:"revision"`
	LocalRoots []LocalRoot       `json:"localRoots"`
	Upload     UploadSettings    `json:"upload"`
	Yun139     Yun139Credentials `json:"yun139"`
}

type LocalRoot struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
	Mode string `json:"mode"`
}

func (r LocalRoot) Writable() bool {
	return r.Mode == RootModeReadWrite
}

type UploadSettings struct {
	MaxConcurrentFiles int `json:"maxConcurrentFiles"`
}

type Yun139Credentials struct {
	Authorization string `json:"authorization"`
	Account       string `json:"account"`
	Username      string `json:"username"`
	Password      string `json:"password"`
	MailCookies   string `json:"mailCookies"`
	UserDomainID  string `json:"userDomainId"`
}

func (c Yun139Credentials) AuthorizationConfigured() bool {
	return c.Authorization != ""
}

func (c Yun139Credentials) PasswordLoginConfigured() bool {
	return c.Username != "" && c.Password != "" && c.MailCookies != ""
}

func (c Yun139Credentials) Configured() bool {
	return c.AuthorizationConfigured() || c.PasswordLoginConfigured()
}

func (c Yun139Credentials) Empty() bool {
	return c == (Yun139Credentials{})
}

type SettingsView struct {
	Version    int               `json:"version"`
	Revision   uint64            `json:"revision"`
	LocalRoots []LocalRootStatus `json:"localRoots"`
	Upload     UploadSettings    `json:"upload"`
	Yun139     Yun139Status      `json:"yun139"`
}

type LocalRootStatus struct {
	LocalRoot
	Available bool   `json:"available"`
	Error     string `json:"error,omitempty"`
}

type Yun139Status struct {
	Account                 string `json:"account,omitempty"`
	Configured              bool   `json:"configured"`
	AuthorizationConfigured bool   `json:"authorizationConfigured"`
	PasswordLoginConfigured bool   `json:"passwordLoginConfigured"`
	Connected               bool   `json:"connected"`
	LastError               string `json:"lastError,omitempty"`
}

type BootstrapRequest struct {
	LocalRoots []LocalRoot       `json:"localRoots" binding:"required,min=1"`
	Upload     UploadSettings    `json:"upload"`
	Yun139     Yun139Credentials `json:"yun139"`
}

type UpdateUploadSettingsRequest struct {
	Revision           uint64 `json:"revision" binding:"required"`
	MaxConcurrentFiles int    `json:"maxConcurrentFiles" binding:"required"`
}

type UpdateYun139Request struct {
	Revision uint64            `json:"revision" binding:"required"`
	Yun139   Yun139Credentials `json:"yun139" binding:"required"`
}

type CreateLocalRootRequest struct {
	Revision uint64    `json:"revision" binding:"required"`
	Root     LocalRoot `json:"root" binding:"required"`
}

type UpdateLocalRootRequest struct {
	Revision uint64    `json:"revision" binding:"required"`
	Root     LocalRoot `json:"root" binding:"required"`
}
