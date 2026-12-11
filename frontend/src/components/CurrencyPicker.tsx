import { useState } from "react"
import {
  Combobox,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxInput,
  ComboboxItem,
  ComboboxList,
} from "@/components/ui/combobox"

const currencyNames = new Intl.DisplayNames(undefined, { type: "currency" })
const currencies = Intl.supportedValuesOf("currency")
  .filter((code) => code !== "XXX")
  .map((code) => ({ code, label: `${currencyNames.of(code) ?? code} (${code})` }))
  .sort((left, right) => left.label.localeCompare(right.label))

function labelFor(code: string) {
  return currencies.find((currency) => currency.code === code)?.label ?? code
}

type CurrencyPickerProps = {
  id: string
  value: string
  onChange: (value: string) => void
  /** Optionally restrict which currency codes can be chosen. */
  filter?: (code: string) => boolean
}

export function CurrencyPicker({ id, value, onChange, filter }: CurrencyPickerProps) {
  const [inputValue, setInputValue] = useState(() => labelFor(value))
  const [previousValue, setPreviousValue] = useState(value)

  // Sync the text with an externally changed value (including reset to "") during render.
  if (previousValue !== value) {
    setPreviousValue(value)
    setInputValue(value ? labelFor(value) : "")
  }

  const query = inputValue.trim().toLocaleLowerCase()
  const matches = currencies.filter(
    ({ code, label }) =>
      (!filter || filter(code)) && `${label} ${code}`.toLocaleLowerCase().includes(query),
  )
  const unselected = inputValue.trim() !== "" && !value

  return (
    <>
    <Combobox
      name="currency"
      autoHighlight
      required
      value={value || null}
      inputValue={inputValue}
      onValueChange={(nextValue) => {
        const code = typeof nextValue === "string" ? nextValue : ""
        onChange(code)
        if (code) setInputValue(labelFor(code))
      }}
      onInputValueChange={(nextValue, eventDetails) => {
        setInputValue(nextValue)
        if (eventDetails.reason === "input-change" || eventDetails.reason === "input-clear") {
          onChange("")
        }
      }}
      itemToStringLabel={labelFor}
    >
      <ComboboxInput
        id={id}
        placeholder="Search currencies"
        autoComplete="off"
        showClear
        className="w-full"
      >
        <ComboboxContent>
          <ComboboxList>
            {matches.map(({ code, label }) => (
              <ComboboxItem key={code} value={code}>{label}</ComboboxItem>
            ))}
            {matches.length === 0 && <ComboboxEmpty>No matching currencies.</ComboboxEmpty>}
          </ComboboxList>
        </ComboboxContent>
      </ComboboxInput>
    </Combobox>
    {unselected && (
      <p className="text-sm text-muted-foreground">Choose a currency from the list.</p>
    )}
    </>
  )
}
