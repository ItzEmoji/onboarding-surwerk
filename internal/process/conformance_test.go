package process

import (
	"encoding/xml"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
)

type bpmnNode struct {
	XMLName  xml.Name
	ID       string     `xml:"id,attr"`
	Name     string     `xml:"name,attr"`
	Source   string     `xml:"sourceRef,attr"`
	Target   string     `xml:"targetRef,attr"`
	Attached string     `xml:"attachedToRef,attr"`
	Cancel   string     `xml:"cancelActivity,attr"`
	Text     string     `xml:",chardata"`
	Children []bpmnNode `xml:",any"`
}

// TestConformance_DefinitionsMatchBPMNFile proves that the software follows the
// model: elements, types, lanes, flows, gateway labels and boundary events.
func TestConformance_DefinitionsMatchBPMNFile(t *testing.T) {
	content, err := os.ReadFile("../../docs/bpmn/Onboarding_Surrwerk.bpmn")
	if err != nil {
		t.Fatal(err)
	}
	var root bpmnNode
	if err := xml.Unmarshal(content, &root); err != nil {
		t.Fatal(err)
	}
	processes := map[string]bpmnNode{}
	for _, node := range root.Children {
		if node.XMLName.Local == "process" {
			processes[node.ID] = node
		}
	}
	if len(processes) != 2 {
		t.Fatalf("the model contains %d processes, want 2", len(processes))
	}
	for id, caseType := range map[string]model.CaseType{
		"Process_P_Eintritt": model.Onboarding, "Process_P_Austritt": model.Offboarding,
	} {
		t.Run(id, func(t *testing.T) { compare(t, processes[id], For(caseType)) })
	}
}

func compare(t *testing.T, process bpmnNode, definition *Definition) {
	lanes := map[string]string{}
	var elements []Element
	var flows []Flow
	for _, node := range process.Children {
		switch node.XMLName.Local {
		case "laneSet":
			for _, lane := range node.Children {
				for _, ref := range lane.Children {
					lanes[strings.TrimSpace(ref.Text)] = lane.Name
				}
			}
		case "sequenceFlow":
			flows = append(flows, Flow{node.Source, node.Target, node.Name})
		case "textAnnotation", "association", "documentation", "extensionElements":
		default:
			element := Element{ID: node.ID, Name: node.Name, Kind: Kind(node.XMLName.Local), AttachedTo: node.Attached}
			for _, child := range node.Children {
				if trigger, ok := strings.CutSuffix(child.XMLName.Local, "EventDefinition"); ok {
					element.Trigger = Trigger(trigger)
				}
			}
			if element.Kind == BoundaryEvent && node.Cancel != "false" {
				t.Errorf("%s interrupts its task, but the engine only knows non-interrupting events", node.ID)
			}
			elements = append(elements, element)
		}
	}
	for i := range elements {
		elements[i].Lane = lanes[elements[i].ID]
	}
	if len(elements) == 0 || len(flows) == 0 {
		t.Fatal("the model could not be read")
	}
	diff(t, "element", elements, definition.Elements)
	diff(t, "flow", flows, definition.Flows)
}

func diff[T comparable](t *testing.T, what string, want, got []T) {
	t.Helper()
	for _, item := range want {
		if !slices.Contains(got, item) {
			t.Errorf("%s from the model is missing or different in the code: %+v", what, item)
		}
	}
	for _, item := range got {
		if !slices.Contains(want, item) {
			t.Errorf("%s from the code is missing or different in the model: %+v", what, item)
		}
	}
	if len(want) != len(got) {
		t.Errorf("the model has %d %ss, the code %d", len(want), what, len(got))
	}
}
