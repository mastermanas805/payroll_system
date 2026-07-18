package domain

// ContactInfo is a value object holding an employee's contact details.
type ContactInfo struct {
	Email string
	Phone string
}

// Employee is pure identity — it never mutates type, compensation, or
// jurisdiction directly. Those live on the append-only EmploymentRecord
// timeline instead.
type Employee struct {
	ID      string
	Name    string
	Contact ContactInfo
}
