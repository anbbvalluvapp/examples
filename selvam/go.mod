module selvam

go 1.26.4

require (
	valluvapp/dmodels v0.0.0
	valluvapp/shared v0.0.0
)

replace valluvapp/shared => ../../shared/shared

replace valluvapp/dmodels => ../../shared/dmodels
