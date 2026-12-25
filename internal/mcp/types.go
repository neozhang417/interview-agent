package mcp

// RepoInfo 仓库信息
type RepoInfo struct {
	Name  string `json:"name"`
	URL   string `json:"url"`
	Stars int    `json:"stars"`
	Desc  string `json:"desc"`
}
