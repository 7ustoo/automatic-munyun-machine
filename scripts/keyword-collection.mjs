import { parseKeywordBatchSize } from './batch-size.mjs';
import { keywordListingUrl, keywordCandidateKey, keywordExportKey, applyRedirectUrl, directApplyUrl } from './hcafe-apply-links.mjs';
export { keywordListingUrl, keywordListingKey } from './hcafe-apply-links.mjs';

export function buildKeywordCollection(rows, term, requested, coverage = [], csvLinks = 'direct') {
  const keyword = String(term || '').trim();
  const limit = parseKeywordBatchSize(requested);
  if (!keyword || keyword.length > 120 || /[\r\n\0]/.test(keyword) || !limit) {
    throw new Error('Keyword collection requires a term and a positive whole number or "all".');
  }
  const valid = (Array.isArray(rows) ? rows : []).filter(r => keywordCandidateKey(r) && keywordExportKey(r, csvLinks));
  const unique = new Map();
  for (const row of valid) unique.set(keywordExportKey(row, csvLinks), { ...row,
    href: keywordListingUrl(row.viewjobUrl || row.href) || directApplyUrl(row.href) || applyRedirectUrl(row.applyRedirectUrl), directUrl: directApplyUrl(row.directUrl) });
  const pullAll = limit === 'all';
  const top = [...unique.values()].slice(0, pullAll ? unique.size : limit).map(r => ({ ...r, q: keyword }));
  return {
    top,
    funnel: {
      mode: 'keyword', keyword, raw: valid.length,
      directApplyLinks: csvLinks !== 'listing', csvLinks,
      applyRedirectCount: top.filter(row => !row.directUrl && row.applyRedirectUrl).length,
      uniqueBeforeFilter: unique.size, droppedDuplicates: valid.length - unique.size,
      keptAfterFilter: unique.size, afterDedup: unique.size,
      pullAll, targetJobsPerBatch: pullAll ? null : limit, sent: top.length,
      searchCoverage: coverage, searchIncomplete: coverage.some(q => !q.complete && !q.targetReached),
      smartMatchStatus: 'skipped',
    },
  };
}
