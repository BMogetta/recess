import { useMutation } from '@tanstack/react-query'
import { useRouterState } from '@tanstack/react-router'
import { type ChangeEvent, type FormEvent, useEffect, useId, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { ApiError } from '@/lib/api'
import type { CreateFeedbackRequest, FeedbackCategory } from '@/lib/schema-generated.zod'
import { feedbackCategorySchema } from '@/lib/schema-generated.zod'
import { Icon } from '@/ui/icons'
import { ModalOverlay } from '@/ui/ModalOverlay'
import { testId } from '@/utils/testId'
import { feedback } from './api'
import styles from './FeedbackDialog.module.css'
import {
  appVersion,
  checkScreenshot,
  dataUrlBase64,
  readAsDataUrl,
  routeTemplate,
  SCREENSHOT_TYPES,
  type ScreenshotProblem,
  type ScreenshotType,
} from './screenshot'

/** Same limit as create_feedback.request.json; the server enforces it. */
export const FEEDBACK_DESCRIPTION_MAX = 2000

const VERSION = appVersion(import.meta.env.VITE_APP_VERSION)

interface Props {
  playerId: string
  onClose: () => void
}

interface Attachment {
  file: File
  type: ScreenshotType
  /** `data:` URL of the file: the preview, and the payload once sent. */
  dataUrl: string
}

/**
 * Feedback and bug report form, opened from the user menu. The app version
 * and the route template of the current page go with the report; nothing
 * else about the player beyond their id (which the server takes from the
 * session).
 */
export function FeedbackDialog({ playerId, onClose }: Props) {
  const { t } = useTranslation()
  const uid = useId()
  const id = (name: string) => `${uid}-${name}`
  const routeId = useRouterState({ select: s => s.matches?.[s.matches.length - 1]?.routeId })
  const route = routeTemplate(routeId)

  const [category, setCategory] = useState<FeedbackCategory>('bug')
  const [description, setDescription] = useState('')
  const [attachment, setAttachment] = useState<Attachment | null>(null)
  const [fileProblem, setFileProblem] = useState<ScreenshotProblem | null>(null)
  const fileInput = useRef<HTMLInputElement>(null)
  const refocusPicker = useRef(false)
  // Bumped on every pick and removal, so a slow read of an older pick never
  // replaces a newer choice.
  const pickSeq = useRef(0)

  const send = useMutation({
    mutationFn: async () => {
      const body: CreateFeedbackRequest = {
        category,
        description: description.trim(),
        app_version: VERSION,
        route,
      }
      if (attachment) {
        body.screenshot = {
          content_type: attachment.type,
          data: dataUrlBase64(attachment.dataUrl),
        }
      }
      return feedback.send(playerId, body)
    },
  })

  async function pickFile(e: ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0]
    e.target.value = ''
    if (!file) return
    const seq = ++pickSeq.current
    const problem = checkScreenshot(file)
    setFileProblem(problem)
    if (problem) return
    let dataUrl: string
    try {
      dataUrl = await readAsDataUrl(file)
    } catch {
      if (seq === pickSeq.current) setFileProblem('read')
      return
    }
    if (seq !== pickSeq.current) return
    setAttachment({ file, type: file.type as ScreenshotType, dataUrl })
  }

  function removeFile() {
    pickSeq.current++
    setAttachment(null)
    setFileProblem(null)
    refocusPicker.current = true
  }

  // "Remove" disappears with the attachment: focus the picker, which is
  // visible again after this render.
  useEffect(() => {
    if (!attachment && refocusPicker.current) {
      refocusPicker.current = false
      fileInput.current?.focus()
    }
  }, [attachment])

  // While a report is on its way the dialog stays open, so the player sees
  // whether it arrived (each attempt spends the hourly budget).
  function close() {
    if (!send.isPending) onClose()
  }

  function submit(e: FormEvent) {
    e.preventDefault()
    if (!description.trim() || send.isPending) return
    send.mutate()
  }

  const error = !send.error
    ? null
    : send.error instanceof ApiError && send.error.status === 429
      ? t('feedback.rateLimited')
      : t('feedback.sendFailed')

  return (
    <ModalOverlay onClose={close}>
      <div
        className={styles.modal}
        role='dialog'
        aria-modal='true'
        aria-labelledby={id('title')}
        {...testId('feedback-dialog')}
      >
        <header className={styles.header}>
          <h2 className={styles.heading} id={id('title')}>
            {t('feedback.title')}
          </h2>
          <button
            type='button'
            className='btn btn-ghost btn-sm'
            onClick={close}
            disabled={send.isPending}
            aria-label={t('common.close')}
          >
            <Icon name='close' />
          </button>
        </header>

        {send.isSuccess ? (
          <div className={styles.done} role='status' {...testId('feedback-sent')}>
            <Icon name='check' className={styles.doneIcon} />
            <p>{t('feedback.thanks')}</p>
            <button type='button' className='btn btn-primary' onClick={onClose}>
              {t('common.close')}
            </button>
          </div>
        ) : (
          <form className={styles.form} onSubmit={submit}>
            <p className={styles.intro}>{t('feedback.intro')}</p>

            <div className={styles.field}>
              <label htmlFor={id('category')}>{t('feedback.category')}</label>
              <select
                id={id('category')}
                className='input'
                value={category}
                onChange={e => setCategory(e.target.value as FeedbackCategory)}
                {...testId('feedback-category')}
              >
                {feedbackCategorySchema.options.map(c => (
                  <option key={c} value={c}>
                    {t(`feedback.categories.${c}`)}
                  </option>
                ))}
              </select>
            </div>

            <div className={styles.field}>
              <label htmlFor={id('description')}>{t('feedback.description')}</label>
              <textarea
                id={id('description')}
                className={`input ${styles.textarea}`}
                value={description}
                maxLength={FEEDBACK_DESCRIPTION_MAX}
                rows={6}
                required={true}
                placeholder={t(`feedback.placeholders.${category}`)}
                aria-describedby={id('description-count')}
                onChange={e => setDescription(e.target.value)}
                {...testId('feedback-description')}
              />
              <span className={styles.counter} id={id('description-count')}>
                {t('feedback.charsLeft', {
                  count: FEEDBACK_DESCRIPTION_MAX - description.length,
                })}
              </span>
            </div>

            <div className={styles.field}>
              <label htmlFor={id('screenshot')}>{t('feedback.screenshot')}</label>
              {attachment ? (
                <div className={styles.attachment} {...testId('feedback-attachment')}>
                  <img
                    src={attachment.dataUrl}
                    alt={t('feedback.screenshotPreview')}
                    className={styles.preview}
                  />
                  <span className={styles.fileName}>{attachment.file.name}</span>
                  <button
                    type='button'
                    className='btn btn-ghost btn-sm'
                    onClick={removeFile}
                    {...testId('feedback-remove-screenshot')}
                  >
                    {t('feedback.removeScreenshot')}
                  </button>
                </div>
              ) : null}
              <input
                ref={fileInput}
                id={id('screenshot')}
                type='file'
                accept={SCREENSHOT_TYPES.join(',')}
                className={attachment ? styles.hiddenInput : styles.fileInput}
                tabIndex={attachment ? -1 : undefined}
                aria-describedby={id('screenshot-hint')}
                aria-invalid={fileProblem ? true : undefined}
                onChange={pickFile}
                {...testId('feedback-screenshot')}
              />
              <span
                className={fileProblem ? styles.fieldError : styles.hint}
                id={id('screenshot-hint')}
                role={fileProblem ? 'alert' : undefined}
              >
                {fileProblem
                  ? t(`feedback.screenshotProblems.${fileProblem}`)
                  : t('feedback.screenshotHint')}
              </span>
            </div>

            <p className={styles.attached} {...testId('feedback-context')}>
              {t('feedback.attached', { version: VERSION, route })}
            </p>

            <footer className={styles.footer}>
              {error && (
                <p className={styles.error} role='alert' {...testId('feedback-error')}>
                  {error}
                </p>
              )}
              <button
                type='button'
                className='btn btn-ghost'
                onClick={close}
                disabled={send.isPending}
              >
                {t('common.cancel')}
              </button>
              <button
                type='submit'
                className='btn btn-primary'
                disabled={send.isPending || !description.trim()}
                {...testId('feedback-submit')}
              >
                {send.isPending ? t('feedback.sending') : t('feedback.send')}
              </button>
            </footer>
          </form>
        )}
      </div>
    </ModalOverlay>
  )
}
