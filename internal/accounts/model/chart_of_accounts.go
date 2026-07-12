package model

type AccountNode struct {
	ID            string        `bson:"_id" json:"id"`
	Code          string        `bson:"code" json:"code"`
	Name          string        `bson:"name" json:"name"`
	AccountType   string        `bson:"accountType" json:"accountType"`
	ParentCode    string        `bson:"parentCode,omitempty" json:"parentCode,omitempty"`
	Children      []AccountNode `bson:"children,omitempty" json:"children,omitempty"`
	NormalBalance string        `bson:"normalBalance" json:"normalBalance"`
}
