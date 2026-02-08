package folders

type Folder struct {
	ID         int64   `json:"id"`
	ParentID   *int64  `json:"parentId"`
	Name       string  `json:"name"`
	OwnerID    int64   `json:"ownerId"`
	Color      *string `json:"color,omitempty"`
	CreatedAt  string  `json:"createdAt"`
	ItemsCount int64   `json:"itemsCount"`
	Shared     bool    `json:"shared"`
	SortOrder  int64   `json:"-"`
}

type File struct {
	ID        int64  `json:"id"`
	FolderID  int64  `json:"folderId"`
	Name      string `json:"name"`
	OwnerID   int64  `json:"ownerId"`
	Size      int64  `json:"sizeBytes"`
	MimeType  string `json:"mimeType"`
	UpdatedAt string `json:"updatedAt"`
	Shared    bool   `json:"shared"`
}

type FolderNode struct {
	ID       int64        `json:"id"`
	Name     string       `json:"name"`
	OwnerID  int64        `json:"ownerId"`
	Color    *string      `json:"color,omitempty"`
	Children []FolderNode `json:"children"`
}

type ChildrenResponse struct {
	FolderID int64    `json:"folderId"`
	Folder   Folder   `json:"folder"`
	Folders  []Folder `json:"folders"`
	Files    []File   `json:"files"`
}
