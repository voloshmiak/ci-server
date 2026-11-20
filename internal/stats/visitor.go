package stats

type Visitor interface {
	VisitProduct(*Product)
	VisitProject(*Project)
	VisitBuild(*Build)
}
