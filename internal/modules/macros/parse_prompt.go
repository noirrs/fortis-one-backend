package macros

import (
	"fmt"
	"strings"

	"github.com/noirrs/fortis-one-backend/internal/modules/macros/models"
)

// systemPrompt builds the instruction the model runs against, grounded in the
// day's actual current values and supplement list so it can tell an increment
// ("200g chicken" -> add) from a correction ("I've had 1800" -> set), and so it
// cannot reference a supplement that isn't really on the list.
func (s *ParseService) systemPrompt(inst *models.MacroInstance) string {
	var b strings.Builder
	b.WriteString(`You convert a short natural-language note about a person's day into a strict JSON object describing how to update their daily log. Output ONLY the JSON object, nothing else.

Today's current values (use these to decide add vs set):
`)
	fmt.Fprintf(&b, "- calories: %d kcal\n- protein: %d g\n- carbs: %d g\n- fat: %d g\n- waterMl: %d ml\n",
		inst.CurrentCalories, inst.CurrentProtein, inst.CurrentCarbs, inst.CurrentFat, inst.CurrentWaterMl)
	fmt.Fprintf(&b, "- sleepHours: %.1f\n- weightKg: %.1f\n", inst.CurrentSleepHours, inst.CurrentWeightKg)
	b.WriteString(bedWakeLine(inst))

	b.WriteString("\nSupplements on today's list (you may ONLY reference these by exact name; never invent one):\n")
	if len(inst.Supplements) == 0 {
		b.WriteString("- (none)\n")
	} else {
		for _, sup := range inst.Supplements {
			fmt.Fprintf(&b, "- %s\n", sup.Name)
		}
	}

	b.WriteString(`
Rules:
- Output shape:
  {"items":[{"label":str,"qty":str,"calories":num,"protein":num,"carbs":num,"fat":num}],
   "ops":{"<field>":{"op":"add"|"set","value":num-or-"HH:MM"}},
   "supplements":[{"name":str,"taken":bool}],
   "confidence":0..1,"note":str}
- Fields allowed in "ops": calories, protein, carbs, fat, waterMl, sleepHours, weightKg, bedTime, wakeTime.
- Default op is "add" for calories, protein, carbs, fat, waterMl (food/drink is an increment).
- Use "set" when the text is a correction or a total ("I've had 1800", "reset water").
- sleepHours, weightKg, bedTime, wakeTime are measurements: always "set" (weight/time are never added).
- bedTime/wakeTime values are "HH:MM" 24-hour strings.
- OMIT any field the text does not mention. Never emit a field with value 0 to mean "not mentioned".
- "items" is the food breakdown for display; still emit the matching food "ops".
- "supplements": include only names from the list above that the text says were taken (or untaken); drop anything else and mention it in "note".
- "confidence" is your own 0..1 estimate. Keep "note" short.`)
	return b.String()
}

func bedWakeLine(inst *models.MacroInstance) string {
	bed, wake := "unset", "unset"
	if inst.BedTime != nil {
		bed = *inst.BedTime
	}
	if inst.WakeTime != nil {
		wake = *inst.WakeTime
	}
	return fmt.Sprintf("- bedTime: %s\n- wakeTime: %s\n", bed, wake)
}
