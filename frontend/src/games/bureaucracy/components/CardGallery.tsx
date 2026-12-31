import { useTranslation } from 'react-i18next'
import { Card, CardGallery, type CardGalleryEntry } from '@/ui/cards'
import { CardBack } from './CardBack'
import { DossierFace } from './DossierFace'
import { DOSSIER_TYPES } from './types'

/**
 * Every Bureaucracy card (one face per dossier type) and the back, at every
 * size the app shows cards. Rendered by the dev preview and checked by the
 * card text spec.
 * @package
 */
export function BureaucracyCardGallery() {
  const { t } = useTranslation()
  const entries: CardGalleryEntry[] = [
    ...DOSSIER_TYPES.map(type => ({
      key: type,
      caption: type,
      render: () => <Card front={<DossierFace type={type} />} hoverLift={false} />,
    })),
    {
      key: 'back',
      caption: 'Back',
      render: () => <Card front={<CardBack />} hoverLift={false} />,
    },
  ]
  return <CardGallery id='bureaucracy' title={t('lobby.gameNames.bureaucracy')} entries={entries} />
}
