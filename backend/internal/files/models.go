package files

type FileMeta struct {
	ID        int64  `json:"id"`
	FolderID  int64  `json:"folderId"`
	Name      string `json:"name"`
	Size      int64  `json:"sizeBytes"`
	MimeType  string `json:"mimeType"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}

type FileBase64 struct {
	FileMeta
	Base64 string `json:"base64"`
}
