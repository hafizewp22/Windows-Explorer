package folders

type Folder struct {
	ID        int64  `json:"id"`
	ParentID  *int64 `json:"parentId"`
	Name      string `json:"name"`
	SortOrder int64  `json:"-"`
}

type File struct {
	ID       int64  `json:"id"`
	FolderID int64  `json:"folderId"`
	Name     string `json:"name"`
	Size     int64  `json:"sizeBytes"`
	MimeType string `json:"mimeType"`
}

type FolderNode struct {
	ID       int64        `json:"id"`
	Name     string       `json:"name"`
	Children []FolderNode `json:"children"`
}

type ChildrenResponse struct {
	FolderID int64    `json:"folderId"`
	Folders  []Folder `json:"folders"`
	Files    []File   `json:"files"`
}
