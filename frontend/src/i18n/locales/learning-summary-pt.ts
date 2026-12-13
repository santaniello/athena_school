import type { learningSummaryEn } from './learning-summary-en'

// The Learning summary dialog's strings in Portuguese: the same keys as
// learning-summary-en.ts.
export const learningSummaryPt: typeof learningSummaryEn = {
  close: 'Fechar',
  title: 'Resumo do aprendizado',
  description:
    'O que você aprendeu nesta sessão até agora, escrito pela IA a partir da conversa e das observações do tutor. Pode conter erros.',
  loading: 'Carregando o resumo do aprendizado...',
  loadFailed: 'Não foi possível carregar o resumo do aprendizado.',
  empty:
    'Ainda não há resumo do aprendizado. Gere um para ver os conceitos, os pontos-chave e as lacunas desta sessão.',
  generate: 'Gerar resumo',
  regenerate: 'Gerar novamente',
  generating: 'Escrevendo o resumo... isso pode levar um minuto.',
  cancel: 'Cancelar',
  retry: 'Tentar novamente',
  stale: 'A sessão avançou desde que este resumo foi escrito.',
  waitForReply: 'Aguarde a resposta do tutor terminar.',
  generatedAt: 'Gerado em {{date}} com {{model}}',
  errors: {
    nothing_to_summarize: 'Ainda não há o que resumir. Converse com o tutor primeiro.',
    invalid_generation: 'O resumo gerado não era válido. Tente novamente.',
    generation_in_progress: 'Já existe um resumo do aprendizado sendo gerado.',
    session_not_found: 'Esta sessão de estudo não existe mais.',
    cancelled: 'A geração foi cancelada.',
    timeout: 'A solicitação demorou demais. Tente novamente.',
    generic: 'Não foi possível gerar o resumo do aprendizado. Tente novamente.',
  },
}
