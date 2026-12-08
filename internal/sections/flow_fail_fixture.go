package sections

// failFixtureName is the flow fixture section that fails through Fail. It has no marker, so no flow
// runs it but a test's.
const failFixtureName = "fail_fixture"

// failFixtureMessage is the message it fails with.
const failFixtureMessage = "boom"

func init() {
	Register(FlowRunner, failFixtureName, Section{Fixture: true, Run: func(in Input) int {
		return in.Fail(failFixtureMessage)
	}})
}
