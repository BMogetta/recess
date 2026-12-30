import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useFocusTrap } from '@/hooks/useFocusTrap'
import { testId } from '@/utils/testId'
import { ModalOverlay } from '../ModalOverlay'
import { Popover, usePopover } from '../popover'
import { Avatar } from './Avatar'
import styles from './AvatarBuilder.module.css'
import {
  AVATAR_NONE,
  AVATAR_OPTION_VALUES,
  type AvatarOptionKey,
  type AvatarOptions,
  type AvatarSpec,
  randomAvatarSpec,
} from './avatarSpec'
import { avatarDataUri } from './renderAvatar'

type PartKey = Exclude<AvatarOptionKey, `${string}Color`>
type ColorKey = Extract<AvatarOptionKey, `${string}Color`>

interface Section {
  id: 'face' | 'hair' | 'accessories' | 'background'
  rows: Array<{ part: PartKey } | { color: ColorKey; shownWith?: PartKey }>
}

/** Every editable option, grouped the way a player thinks about a face. */
const SECTIONS: Section[] = [
  {
    id: 'face',
    rows: [
      { part: 'head' },
      { color: 'skinColor' },
      { part: 'eyes' },
      { part: 'eyebrows' },
      { part: 'nose' },
      { part: 'mouth' },
      { part: 'freckles' },
    ],
  },
  {
    id: 'hair',
    rows: [
      { part: 'hair' },
      { color: 'hairColor' },
      { part: 'beard' },
      { part: 'hairAccessories' },
      { color: 'hairAccessoriesColor', shownWith: 'hairAccessories' },
    ],
  },
  {
    id: 'accessories',
    rows: [
      { part: 'glasses' },
      { color: 'glassesColor', shownWith: 'glasses' },
      { part: 'earrings' },
      { color: 'earringsColor', shownWith: 'earrings' },
    ],
  },
  { id: 'background', rows: [{ color: 'backgroundColor' }] },
]

interface Props {
  playerId: string
  initial: AvatarSpec
  onSave: (spec: AvatarSpec) => void
  onClose: () => void
  saving?: boolean
  error?: string | null
}

/**
 * Avatar builder dialog: every Lorelei part the spec allows, a live
 * preview, Randomize, and Save / Cancel. Nothing is stored until Save.
 */
export function AvatarBuilder({ playerId, initial, onSave, onClose, saving, error }: Props) {
  const { t } = useTranslation()
  const trapRef = useFocusTrap<HTMLDivElement>()
  const uid = useId()
  const [draft, setDraft] = useState<AvatarSpec>(initial)

  function set<K extends AvatarOptionKey>(key: K, value: AvatarOptions[K]) {
    setDraft(d => ({ ...d, options: { ...d.options, [key]: value } }))
  }

  const titleId = `${uid}-title`
  return (
    <ModalOverlay onClose={onClose}>
      <div
        ref={trapRef}
        className={styles.modal}
        role='dialog'
        aria-modal='true'
        aria-labelledby={titleId}
        {...testId('avatar-builder')}
      >
        <header className={styles.header}>
          <h2 className={styles.title} id={titleId}>
            {t('avatar.builderTitle')}
          </h2>
          <button
            type='button'
            className='btn btn-ghost btn-sm'
            onClick={onClose}
            aria-label={t('common.close')}
            {...testId('avatar-builder-close')}
          >
            ✕
          </button>
        </header>

        <div className={styles.body}>
          <div className={styles.previewPane}>
            <Avatar
              playerId={playerId}
              spec={draft}
              size='fill'
              className={styles.preview}
              label={t('avatar.preview')}
              testIdSuffix='builder-preview'
            />
            <button
              type='button'
              className='btn btn-secondary btn-sm'
              onClick={() => setDraft(randomAvatarSpec())}
              {...testId('avatar-builder-randomize')}
            >
              {t('avatar.randomize')}
            </button>
          </div>

          <div className={styles.controls}>
            {SECTIONS.map(section => (
              <section
                key={section.id}
                className={styles.section}
                aria-labelledby={`${uid}-${section.id}`}
              >
                <h3 className={styles.sectionTitle} id={`${uid}-${section.id}`}>
                  {t(`avatar.sections.${section.id}`)}
                </h3>
                {section.rows.map(row =>
                  'part' in row ? (
                    <PartRow
                      key={row.part}
                      part={row.part}
                      draft={draft}
                      onChange={value => set(row.part, value as never)}
                    />
                  ) : row.shownWith && draft.options[row.shownWith] === AVATAR_NONE ? null : (
                    <ColorRow
                      key={row.color}
                      color={row.color}
                      value={draft.options[row.color]}
                      onChange={value => set(row.color, value as never)}
                    />
                  ),
                )}
              </section>
            ))}
          </div>
        </div>

        <footer className={styles.footer}>
          {error && (
            <p className={styles.error} role='alert'>
              {error}
            </p>
          )}
          <button
            type='button'
            className='btn btn-ghost'
            onClick={onClose}
            {...testId('avatar-builder-cancel')}
          >
            {t('common.cancel')}
          </button>
          <button
            type='button'
            className='btn btn-primary'
            onClick={() => onSave(draft)}
            disabled={saving}
            {...testId('avatar-builder-save')}
          >
            {saving ? t('avatar.saving') : t('common.save')}
          </button>
        </footer>
      </div>
    </ModalOverlay>
  )
}

function PartRow({
  part,
  draft,
  onChange,
}: {
  part: PartKey
  draft: AvatarSpec
  onChange: (value: string) => void
}) {
  const { t } = useTranslation()
  const values = AVATAR_OPTION_VALUES[part] as readonly string[]
  const current = draft.options[part]
  const index = values.indexOf(current)
  const picker = usePopover()
  const partName = t(`avatar.parts.${part}`)

  const step = (delta: number) => onChange(values[(index + delta + values.length) % values.length])

  const valueLabel =
    current === AVATAR_NONE
      ? t('avatar.none')
      : t('avatar.variantOf', {
          index: values[0] === AVATAR_NONE ? index : index + 1,
          count: values[0] === AVATAR_NONE ? values.length - 1 : values.length,
        })

  return (
    <fieldset className={styles.row}>
      <legend className={styles.rowLabel}>{partName}</legend>
      <div className={styles.stepper}>
        <button
          type='button'
          className='btn btn-ghost btn-sm'
          onClick={() => step(-1)}
          aria-label={t('avatar.previous', { part: partName })}
          {...testId(`avatar-${part}-prev`)}
        >
          ‹
        </button>
        <span className={styles.value} aria-live='polite' {...testId(`avatar-${part}-value`)}>
          {valueLabel}
        </span>
        <button
          type='button'
          className='btn btn-ghost btn-sm'
          onClick={() => step(1)}
          aria-label={t('avatar.next', { part: partName })}
          {...testId(`avatar-${part}-next`)}
        >
          ›
        </button>
        <button
          type='button'
          className='btn btn-secondary btn-sm'
          {...picker.triggerProps}
          aria-label={t('avatar.browse', { part: partName })}
          {...testId(`avatar-${part}-browse`)}
        >
          {t('avatar.browseShort')}
        </button>
      </div>
      <Popover
        {...picker.popoverProps}
        placement='bottom-end'
        aria-label={t('avatar.browse', { part: partName })}
        className={styles.pickerPanel}
        initialFocus={panel =>
          panel.querySelector<HTMLElement>('[aria-pressed="true"]') ??
          panel.querySelector<HTMLElement>('button')
        }
        testId={`avatar-${part}-picker`}
      >
        <div className={styles.grid}>
          {values.map((value, i) => {
            const preview: AvatarSpec = {
              ...draft,
              options: { ...draft.options, [part]: value },
            }
            const label =
              value === AVATAR_NONE
                ? t('avatar.none')
                : t('avatar.variantOf', {
                    index: values[0] === AVATAR_NONE ? i : i + 1,
                    count: values[0] === AVATAR_NONE ? values.length - 1 : values.length,
                  })
            return (
              <button
                key={value}
                type='button'
                className={styles.thumb}
                aria-pressed={value === current}
                aria-label={`${partName}: ${label}`}
                onClick={() => {
                  onChange(value)
                  picker.close()
                }}
                {...testId(`avatar-${part}-option-${value}`)}
              >
                <img src={avatarDataUri(preview)} alt='' className={styles.thumbImg} />
              </button>
            )
          })}
        </div>
      </Popover>
    </fieldset>
  )
}

function ColorRow({
  color,
  value,
  onChange,
}: {
  color: ColorKey
  value: string
  onChange: (value: string) => void
}) {
  const { t } = useTranslation()
  const name = useId()
  const values = AVATAR_OPTION_VALUES[color] as readonly string[]
  const partName = t(`avatar.parts.${color}`)
  return (
    <fieldset className={styles.row}>
      <legend className={styles.rowLabel}>{partName}</legend>
      <div className={styles.swatches}>
        {values.map((hex, i) => {
          const transparent = hex === 'transparent'
          return (
            <label key={hex} className={styles.swatchLabel}>
              <input
                type='radio'
                name={name}
                value={hex}
                checked={value === hex}
                onChange={() => onChange(hex)}
                className={styles.swatchInput}
                aria-label={
                  transparent
                    ? t('avatar.none')
                    : t('avatar.swatch', { part: partName, index: i + 1, count: values.length })
                }
                {...testId(`avatar-${color}-${hex}`)}
              />
              <span
                className={`${styles.swatch} ${transparent ? styles.swatchNone : ''}`}
                // Spec data, not a theme colour: the swatch shows the exact
                // value the SVG will use.
                style={transparent ? undefined : { backgroundColor: `#${hex}` }}
                aria-hidden='true'
              />
            </label>
          )
        })}
      </div>
    </fieldset>
  )
}
