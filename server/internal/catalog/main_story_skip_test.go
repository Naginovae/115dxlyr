package catalog

import (
	"dnflocal/internal/pvf"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func storyDef(id uint32, groups ...[]uint32) QuestDefinition {
	return QuestDefinition{ID: id, Grade: "[epic]", ExposedByNPC: -1, MinimumLevel: 2, MaximumLevel: 115, PrerequisiteGroups: groups}
}

func TestMainStoryPrerequisitesAndExclusions(t *testing.T) {
	q := &QuestCatalog{Quests: map[uint32]QuestDefinition{
		1: storyDef(1),
		2: storyDef(2, []uint32{1, 400}),
		3: storyDef(3, []uint32{77}, []uint32{1, 99}),
		4: storyDef(4, []uint32{3}),
		5: storyDef(5, []uint32{6}),
		6: storyDef(6, []uint32{5}),
	}}
	for i := uint32(10); i < 23; i++ {
		d := storyDef(i)
		switch i {
		case 10:
			d.Grade = "[side]"
		case 11:
			d.Grade = "[episode]"
		case 12:
			d.MinimumLevel = 101
		case 13:
			d.MaximumLevel = 99
		case 14:
			d.Jobs = []string{"[mage]"}
		case 15:
			d.IsEvent = true
		case 16:
			d.HasCreatureRequirement = true
		case 17:
			d.JobChangeQuest = 1
		case 18:
			d.GrowTypes = []int32{5}
		case 19:
			d.Pending = []string{"unsupported prerequisite condition"}
		case 20:
			d.CollisionQuests = []uint32{70}
		case 21:
			d.Prerequisites = []uint32{20}
		case 22:
			d.Script.Cells = []pvf.Token{{Type: 3, Text: "[isNotClear LevelUp System]"}, {Value: 1}}
		}
		q.Quests[i] = d
	}
	saved := map[uint32]string{99: "completed", 70: "accepted", 3: "abandoned"}
	old := maps.Clone(saved)
	if got := MainStorySkipPlan(q, 100, "[swordman]", 1, saved); !slices.Equal(got, []uint16{1, 3, 4}) {
		t.Fatalf("unexpected completion %v", got)
	}
	if !maps.Equal(saved, old) {
		t.Fatal("plan mutated live states")
	}
}

func TestMainStoryAnswerRequiresItsQuestionAndRespectsSelection(t *testing.T) {
	question := storyDef(1, []uint32{99})
	question.Kind = "[question]"
	q := &QuestCatalog{Quests: map[uint32]QuestDefinition{1: question, 4: storyDef(4, []uint32{2}, []uint32{3})}}
	for i := uint32(2); i <= 3; i++ {
		d := storyDef(i)
		d.Script.Cells = []pvf.Token{{Type: 3, Text: "[pre required quest answer]"}, {Value: 1}, {Value: int32(i - 2)}}
		q.Quests[i] = d
	}
	if ids := MainStorySkipPlan(q, 100, "[swordman]", 1, nil); len(ids) > 0 {
		t.Fatal(ids)
	}
	states := map[uint32]string{99: "completed"}
	if ids := MainStorySkipPlan(q, 100, "[swordman]", 1, states); !slices.Equal(ids, []uint16{1, 2, 4}) {
		t.Fatal(ids)
	}
	states[1], states[3] = "completed", "accepted"
	if ids := MainStorySkipPlan(q, 100, "[swordman]", 1, states); !slices.Equal(ids, []uint16{3, 4}) {
		t.Fatal(ids)
	}
	states[3] = "completed"
	if ids := MainStorySkipPlan(q, 100, "[swordman]", 1, states); !slices.Equal(ids, []uint16{4}) {
		t.Fatal(ids)
	}
}

func TestMainStoryCNBranches(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("set DNF_TEST_CATALOG_DIR to the CN catalog")
	}
	q, err := LoadQuests(filepath.Join(dir, "quests.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		job           string
		growth, level byte
		must, exclude []uint16
	}{
		{"[at swordman]", 1, 2, []uint16{3145}, []uint16{4873, 21019}},
		{"[at swordman]", 1, 10, []uint16{3149}, []uint16{3150}},
		{"[at swordman]", 1, 109, []uint16{13479}, []uint16{21019}},
		{"[at swordman]", 2, 110, []uint16{3869, 3872, 12363, 21019}, []uint16{12351, 21020, 22988}},
		{"[gunner]", 5, 110, []uint16{13735, 21019}, []uint16{13726}},
		{"[knight]", 4, 110, []uint16{21020, 21026, 21019}, []uint16{21008, 21014}},
		{"[knight]", 3, 110, []uint16{21008, 21014, 21019}, []uint16{21020, 21026}},
		{"[imperial knight]", 1, 115, []uint16{23134, 23135, 21019}, []uint16{3868, 3869, 23136}},
	} {
		ids := MainStorySkipPlan(&q, tc.level, tc.job, tc.growth, nil)
		for _, id := range tc.must {
			if !slices.Contains(ids, id) {
				t.Errorf("%s branch %d level %d missing %d", tc.job, tc.growth, tc.level, id)
			}
		}
		for _, id := range tc.exclude {
			if slices.Contains(ids, id) {
				t.Errorf("%s branch %d level %d received %d", tc.job, tc.growth, tc.level, id)
			}
		}
	}
}
