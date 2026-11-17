<template>
  <AppLayout>
    <div class="console-data-page console-admin-page console-admin-detection detection-center">
      <header class="page-hero">
        <span class="page-icon">
          <Icon name="beaker" size="lg" :stroke-width="2" />
        </span>
        <div class="page-heading">
          <h1>{{ t('admin.detectionCenter.title') }}</h1>
          <p>{{ t('admin.detectionCenter.description') }}</p>
        </div>
        <ol class="workflow" :aria-label="t('admin.detectionCenter.workflow')">
          <li :class="{ 'is-complete': canDiscover }"><span>01</span>{{ t('admin.detectionCenter.connectionSettings') }}</li>
          <li :class="{ 'is-complete': selectedModel }"><span>02</span>{{ t('admin.detectionCenter.discover') }}</li>
          <li :class="{ 'is-complete': report }"><span>03</span>{{ t('admin.detectionCenter.result') }}</li>
        </ol>
      </header>

      <section class="panel config-panel">
        <div class="config-heading">
          <div class="panel-title">
            <span class="panel-title-icon"><Icon name="focus" size="sm" :stroke-width="2" /></span>
            <div>
              <h2>{{ t('admin.detectionCenter.configTitle') }}</h2>
              <p class="panel-description">{{ t('admin.detectionCenter.configDescription') }}</p>
            </div>
          </div>
          <span class="security-badge"><Icon name="lock" size="xs" />HTTPS</span>
        </div>

        <div class="config-grid">
          <div class="config-group-heading">
            <h3>{{ t('admin.detectionCenter.connectionSettings') }}</h3>
            <span>{{ t('admin.detectionCenter.keyHint') }}</span>
          </div>
          <label class="field field-half">
            <span>{{ t('admin.detectionCenter.baseUrl') }} <em>*</em></span>
            <div class="control-shell">
              <Icon name="link" size="sm" />
              <input
                v-model.trim="form.base_url"
                type="url"
                spellcheck="false"
                :placeholder="t('admin.detectionCenter.baseUrlPlaceholder')"
                :disabled="busy"
              />
            </div>
          </label>

          <label class="field field-half">
            <span>{{ t('admin.detectionCenter.apiKey') }} <em>*</em></span>
            <div class="control-shell">
              <Icon name="lock" size="sm" />
              <input
                v-model="form.api_key"
                :type="showKey ? 'text' : 'password'"
                autocomplete="off"
                spellcheck="false"
                :placeholder="t('admin.detectionCenter.apiKeyPlaceholder')"
                :disabled="busy"
              />
              <button
                class="icon-action"
                type="button"
                :title="showKey ? t('admin.detectionCenter.hideKey') : t('admin.detectionCenter.showKey')"
                :aria-label="showKey ? t('admin.detectionCenter.hideKey') : t('admin.detectionCenter.showKey')"
                @click.prevent="showKey = !showKey"
              >
                <Icon :name="showKey ? 'eyeOff' : 'eye'" size="sm" />
              </button>
            </div>
          </label>

          <div class="config-group-heading config-group-divider">
            <h3>{{ t('admin.detectionCenter.detectionSettings') }}</h3>
            <span>{{ t('admin.detectionCenter.protocolHint') }}</span>
          </div>
          <label class="field">
            <span>{{ t('admin.detectionCenter.protocol') }} <em>*</em></span>
            <div class="control-shell">
              <Icon name="database" size="sm" />
              <Select
                v-model="form.protocol"
                :disabled="busy"
                @change="clearDiscovery"
                class="min-w-0 flex-1"
                :aria-label="t('admin.detectionCenter.protocol')"
                :options="[
                  { value: 'auto', label: (t('admin.detectionCenter.protocols.auto')) },
                  { value: 'openai', label: (t('admin.detectionCenter.protocols.openai')) },
                  { value: 'anthropic', label: (t('admin.detectionCenter.protocols.anthropic')) },
                  { value: 'gemini', label: (t('admin.detectionCenter.protocols.gemini')) },
                  { value: 'azure_openai', label: (t('admin.detectionCenter.protocols.azure')) },
                  { value: 'bedrock_runtime', label: (t('admin.detectionCenter.protocols.bedrockRuntime')) },
                  { value: 'bedrock_mantle', label: (t('admin.detectionCenter.protocols.bedrockMantle')) },
                  { value: 'anthropic_compatible', label: (t('admin.detectionCenter.protocols.anthropicCompatible')) },
                  { value: 'openai_compatible', label: (t('admin.detectionCenter.protocols.openaiCompatible')) }
                ]"
              />
            </div>
          </label>

          <label class="field">
            <span>{{ t(isBedrockProtocol ? 'admin.detectionCenter.bedrockModelId' : 'admin.detectionCenter.model') }} <em>*</em></span>
            <div class="control-shell">
              <Icon name="cube" size="sm" />
              <input
                v-if="isBedrockProtocol"
                v-model.trim="selectedModel"
                data-testid="bedrock-model-input"
                type="text"
                autocomplete="off"
                spellcheck="false"
                :placeholder="t('admin.detectionCenter.bedrockModelId')"
                :disabled="running"
              />
              <Select
                v-else
                v-model="form.model"
                :disabled="running || !discovery?.models.length"
                class="min-w-0 flex-1"
                :aria-label="t('admin.detectionCenter.model')"
                :options="[
                  { value: '', label: (t('admin.detectionCenter.modelPlaceholder')), disabled: true },
                  ...filteredModels.map((model) => ({ value: model.id, label: (model.id) + (model.provider ? ' · ' + model.provider : '') }))
                ]"
              />
              <button
                v-if="discovery?.models.length && !isBedrockProtocol"
                class="icon-action"
                type="button"
                :title="t('admin.detectionCenter.discover')"
                :aria-label="t('admin.detectionCenter.discover')"
                :disabled="busy || !canDiscover"
                @click.prevent="discoverModels"
              >
                <Icon name="refresh" size="sm" :class="{ spinning: discovering }" />
              </button>
            </div>
          </label>

          <label class="field">
            <span>{{ t('admin.detectionCenter.mode') }} <em>*</em></span>
            <div class="control-shell">
              <Icon name="cpu" size="sm" />
              <Select
                v-model="form.mode"
                :disabled="running"
                class="min-w-0 flex-1"
                :aria-label="t('admin.detectionCenter.mode')"
                :options="[
                  { value: 'standard', label: (t('admin.detectionCenter.modes.standard')) },
                  { value: 'deep', label: (t('admin.detectionCenter.modes.deep')) },
                  { value: 'source', label: (t('admin.detectionCenter.modes.source')) }
                ]"
              />
            </div>
          </label>

          <label class="field field-half">
            <span>{{ t('admin.detectionCenter.authType') }}</span>
            <div class="control-shell">
              <Icon name="lock" size="sm" />
              <Select
                v-model="form.auth_type"
                :disabled="busy"
                class="min-w-0 flex-1"
                :aria-label="t('admin.detectionCenter.authType')"
                :options="[
                  { value: 'api_key', label: (t('admin.detectionCenter.authTypes.apiKey')) },
                  { value: 'bearer', label: (t('admin.detectionCenter.authTypes.bearer')) },
                  { value: 'azure_api_key', label: (t('admin.detectionCenter.authTypes.azureKey')) },
                  { value: 'azure_bearer', label: (t('admin.detectionCenter.authTypes.azureBearer')) },
                  { value: 'bedrock_api_key', label: (t('admin.detectionCenter.authTypes.bedrockKey')) },
                  { value: 'aws_sigv4', label: (t('admin.detectionCenter.authTypes.awsSigV4')) }
                ]"
              />
            </div>
          </label>

          <label class="field field-half">
            <span>{{ t('admin.detectionCenter.budget') }}</span>
            <div class="control-shell"><Icon name="database" size="sm" /><input v-model.number="form.budget_usd" type="number" min="0" step="0.01" :disabled="busy" /></div>
          </label>

          <label v-if="form.protocol === 'azure_openai'" class="field">
            <span>{{ t('admin.detectionCenter.azureDeployment') }}</span>
            <div class="control-shell"><Icon name="cube" size="sm" /><input v-model.trim="form.azure_deployment" type="text" autocomplete="off" :disabled="busy" /></div>
          </label>

          <label v-if="form.protocol === 'azure_openai'" class="field">
            <span>{{ t('admin.detectionCenter.azureApiVersion') }}</span>
            <div class="control-shell"><Icon name="database" size="sm" /><input v-model.trim="form.azure_api_version" type="text" placeholder="2024-10-21 or v1" autocomplete="off" :disabled="busy" /></div>
          </label>

          <label v-if="isBedrockProtocol" class="field">
            <span>{{ t('admin.detectionCenter.awsRegion') }}</span>
            <div class="control-shell"><Icon name="link" size="sm" /><input v-model.trim="form.aws_region" type="text" placeholder="us-east-1" autocomplete="off" :disabled="busy" /></div>
          </label>

          <label v-if="form.auth_type === 'aws_sigv4'" class="field">
            <span>{{ t('admin.detectionCenter.awsAccessKey') }}</span>
            <div class="control-shell"><Icon name="lock" size="sm" /><input v-model.trim="form.aws_access_key_id" type="text" autocomplete="off" :disabled="busy" /></div>
          </label>

          <label v-if="form.auth_type === 'aws_sigv4'" class="field">
            <span>{{ t('admin.detectionCenter.awsSecretKey') }}</span>
            <div class="control-shell"><Icon name="lock" size="sm" /><input v-model="form.aws_secret_access_key" type="password" autocomplete="off" :disabled="busy" /></div>
          </label>

          <label v-if="form.auth_type === 'aws_sigv4'" class="field">
            <span>{{ t('admin.detectionCenter.awsSessionToken') }}</span>
            <div class="control-shell"><Icon name="lock" size="sm" /><input v-model="form.aws_session_token" type="password" autocomplete="off" :disabled="busy" /></div>
          </label>

          <label class="field checkbox-field">
            <input v-model="form.source_authorization" type="checkbox" :disabled="busy" />
            <span>{{ t('admin.detectionCenter.sourceAuthorization') }}</span>
          </label>
        </div>

        <div v-if="errorMessage" class="inline-error" role="alert">
          <Icon name="xCircle" size="sm" />
          <span>{{ errorMessage }}</span>
          <button type="button" :aria-label="t('common.close')" @click="errorMessage = ''"><Icon name="x" size="xs" /></button>
        </div>

        <div class="config-footer">
          <div class="config-meta" role="status" aria-live="polite">
            <span class="security-notice"><Icon name="lock" size="xs" /><span>{{ t('admin.detectionCenter.securityNotice') }}</span></span>
            <span class="cost-note">{{ running ? t('admin.detectionCenter.running') : costHintText }}</span>
          </div>
          <div class="config-actions">
            <button class="btn btn-secondary" type="button" :disabled="busy || !canDiscover" @click="discoverModels">
              <Icon name="refresh" size="sm" :class="{ spinning: discovering }" />
              {{ discovering ? t('admin.detectionCenter.discovering') : t('admin.detectionCenter.discover') }}
            </button>
            <button class="btn btn-primary" type="button" :disabled="running || !selectedModel" @click="runDetection">
              <span v-if="running" class="spinner" />
              <Icon v-else name="play" size="sm" />
              {{ running ? t('admin.detectionCenter.running') : t('admin.detectionCenter.start') }}
            </button>
            <button v-if="running" class="btn btn-secondary" type="button" @click="cancelDetection">
              <Icon name="x" size="sm" />
              {{ t('admin.detectionCenter.cancel') }}
            </button>
          </div>
        </div>
      </section>

      <section class="panel history-panel">
        <div class="result-panel-head">
          <div class="history-heading">
            <div class="panel-title"><span class="panel-title-icon"><Icon name="clock" size="sm" /></span><h2>{{ t('admin.detectionCenter.historyTitle') }}</h2></div>
            <p v-if="!historyItems.length" class="history-empty">{{ t('admin.detectionCenter.historyEmpty') }}</p>
          </div>
          <button class="btn btn-secondary compact-btn" type="button" :disabled="historyLoading" @click="loadHistory()">{{ historyLoading ? t('admin.detectionCenter.loadingHistory') : t('admin.detectionCenter.loadHistory') }}</button>
        </div>
        <form class="history-filters" @submit.prevent="applyHistoryFilters">
          <label class="history-filter-field">
            <span>{{ t('admin.detectionCenter.historyFilterProtocol') }}</span>
            <Select
              v-model="historyProtocolDraft"
              :disabled="historyLoading"
              :aria-label="t('admin.detectionCenter.protocol')"
              :options="[
                { value: '', label: (t('admin.detectionCenter.historyAllProtocols')) },
                ...historyProtocolOptions.map((item) => ({ value: item.value, label: (t(item.label)) }))
              ]"
            />
          </label>
          <label class="history-filter-field history-model-filter">
            <span>{{ t('admin.detectionCenter.historyFilterModel') }}</span>
            <input v-model.trim="historyModelDraft" :disabled="historyLoading" type="search" maxlength="150" :placeholder="t('admin.detectionCenter.historyModelPlaceholder')" />
          </label>
          <label class="history-filter-field">
            <span>{{ t('admin.detectionCenter.historyPageSize') }}</span>
            <Select
              :disabled="historyLoading"
              @change="changeHistoryPageSize"
              v-model="historyPageSize"
              :aria-label="t('admin.detectionCenter.historyPageSize')"
              :options="[
                ...[10, 20, 50, 100].map((size) => ({ value: size, label: String(size) }))
              ]"
            />
          </label>
          <button type="submit" class="btn btn-secondary compact-btn" :disabled="historyLoading">{{ t('admin.detectionCenter.historySearch') }}</button>
        </form>
        <div v-if="historyLoaded" class="history-meta-summary">
          <span>{{ t('admin.detectionCenter.historyTotal', { total: historyTotal }) }}</span>
          <span v-if="historyTotal">{{ t('admin.detectionCenter.historyShowing', { from: (historyPage - 1) * historyPageSize + 1, to: Math.min(historyTotal, historyPage * historyPageSize) }) }}</span>
          <span>{{ t('admin.detectionCenter.historySelected', { count: selectedHistoryIds.length }) }}</span>
        </div>
        <div v-if="historyItems.length" class="history-list">
          <label v-for="item in historyItems" :key="item.report_id" class="history-row">
            <input type="checkbox" :checked="selectedHistoryIds.includes(item.report_id)" @change="toggleHistory(item.report_id)" />
            <button type="button" class="history-main" @click="openHistory(item.report_id)">
              <span class="history-id">{{ item.report_id }}</span>
              <span class="history-meta">{{ item.protocol }} · {{ item.model }} · {{ formatDate(item.completed_at) }}</span>
            </button>
            <span :class="['status-pill', sourceClass(item.source?.level)]">{{ sourceText(item.source?.level) }}</span>
            <button class="mini-action" type="button" :title="t('admin.detectionCenter.exportJson')" @click.stop="exportHistory(item.report_id, 'json')"><Icon name="download" size="xs" /></button>
          </label>
          <button class="btn btn-secondary compact-btn" type="button" :disabled="selectedHistoryIds.length < 2 || comparing" @click="compareHistory">{{ comparing ? t('admin.detectionCenter.comparing') : t('admin.detectionCenter.compare') }}</button>
        </div>
        <div v-if="historyLoaded && historyPages > 1" class="history-pagination">
          <button type="button" class="btn btn-secondary compact-btn" :disabled="historyLoading || historyPage <= 1" @click="goToHistoryPage(historyPage - 1)">{{ t('admin.detectionCenter.historyPrevious') }}</button>
          <span aria-live="polite">{{ t('admin.detectionCenter.historyPageIndicator', { page: historyPage, pages: historyPages }) }}</span>
          <button type="button" class="btn btn-secondary compact-btn" :disabled="historyLoading || historyPage >= historyPages" @click="goToHistoryPage(historyPage + 1)">{{ t('admin.detectionCenter.historyNext') }}</button>
        </div>
        <pre v-if="comparison" class="comparison-output">{{ JSON.stringify(comparison, null, 2) }}</pre>
      </section>

      <section class="summary-row" :aria-label="t('admin.detectionCenter.summaryLabel')">
        <article class="summary-card summary-success">
          <span class="summary-status-icon"><Icon name="checkCircle" size="md" /></span>
          <div class="summary-copy">
            <strong>{{ summaryStats.success }}</strong>
            <span>{{ t('admin.detectionCenter.success') }}</span>
          </div>
        </article>

        <article class="summary-card summary-failed">
          <span class="summary-status-icon"><Icon name="xCircle" size="md" /></span>
          <div class="summary-copy">
            <strong>{{ summaryStats.failed }}</strong>
            <span>{{ t('admin.detectionCenter.failed') }}</span>
          </div>
        </article>

        <article class="summary-card summary-partial">
          <span class="summary-status-icon"><Icon name="exclamationTriangle" size="md" /></span>
          <div class="summary-copy">
            <strong>{{ summaryStats.partial }}</strong>
            <span>{{ t('admin.detectionCenter.partialAvailable') }}</span>
          </div>
        </article>

        <article class="summary-card summary-inconclusive">
          <span class="summary-status-icon"><Icon name="questionCircle" size="md" /></span>
          <div class="summary-copy">
            <strong>{{ summaryStats.inconclusive }}</strong>
            <span>{{ t('admin.detectionCenter.inconclusive') }}</span>
          </div>
        </article>

        <article class="summary-card summary-unavailable">
          <span class="summary-status-icon"><Icon name="minus" size="md" /></span>
          <div class="summary-copy">
            <strong>{{ summaryStats.unavailable }}</strong>
            <span>{{ t('admin.detectionCenter.unavailableSimple') }}</span>
          </div>
        </article>
      </section>

      <section class="results-grid">
        <aside class="panel capability-panel">
          <div class="result-panel-head">
            <div class="panel-title">
              <span class="panel-title-icon">
                <Icon name="clipboard" size="sm" :stroke-width="2" />
              </span>
              <h2>{{ t('admin.detectionCenter.capabilityItems') }}</h2>
            </div>
            <span class="count-text">{{ t('admin.detectionCenter.itemCount', { count: report?.probes.length || 0 }) }}</span>
          </div>

          <div class="capability-list">
            <button
              v-for="item in capabilityRows"
              :key="item.id"
              type="button"
              :class="['capability-row', { active: selectedProbe?.id === item.id, disabled: !report }]"
              :disabled="!report"
              :aria-pressed="selectedProbe?.id === item.id"
              :aria-label="item.name + ': ' + (item.status === 'pending' ? t('admin.detectionCenter.noResult') : statusText(item.status))"
              @click="selectCapability(item.id)"
            >
              <span class="capability-row-icon">
                <Icon :name="item.icon" size="sm" />
              </span>
              <span class="capability-name">{{ item.name }}</span>
              <span v-if="item.status === 'pending'" class="pending-dot">
                <Icon name="minus" size="xs" />
              </span>
              <span v-else :class="['status-dot', statusClass(item.status)]">
                <Icon v-if="item.status === 'success'" name="checkCircle" size="xs" />
                <Icon v-else-if="item.status === 'failed'" name="xCircle" size="xs" />
                <Icon v-else-if="item.status === 'partial'" name="exclamationTriangle" size="xs" />
                <Icon v-else name="minus" size="xs" />
              </span>
            </button>
          </div>
        </aside>

        <article class="panel detail-panel">
          <div class="result-panel-head">
            <div class="panel-title">
              <span class="panel-title-icon">
                <Icon name="document" size="sm" :stroke-width="2" />
              </span>
              <h2>{{ t('admin.detectionCenter.resultDetails') }}</h2>
            </div>

            <div v-if="report" class="detail-actions">
              <button class="mini-action" type="button" :title="t('admin.detectionCenter.copySummary')" @click="copySummary">
                <Icon name="clipboard" size="xs" />
              </button>
              <button class="mini-action" type="button" :title="t('admin.detectionCenter.copyReport')" @click="copyReport">
                <Icon name="copy" size="xs" />
              </button>
              <button class="mini-action" type="button" :title="t('admin.detectionCenter.downloadReport')" @click="downloadReport">
                <Icon name="download" size="xs" />
              </button>
              <Select
                v-model="exportFormat"
                class="export-format min-w-28"
                :aria-label="t('admin.detectionCenter.exportFormat')"
                :options="[
                  { value: 'json', label: 'JSON' },
                  { value: 'csv', label: 'CSV' },
                  { value: 'md', label: 'Markdown' },
                  { value: 'pdf', label: 'PDF' }
                ]"
              />
            </div>
            <span v-else class="empty-status">{{ t('admin.detectionCenter.noResult') }}</span>
          </div>

          <section v-if="report?.source" class="source-conclusion" :class="sourceClass(report.source.level)" aria-live="polite">
            <div class="source-conclusion-head">
              <div>
                <span class="source-conclusion-label">{{ t('admin.detectionCenter.sourceVerification') }}</span>
                <strong>{{ sourceText(report.source.level) }}</strong>
              </div>
              <span class="status-pill">{{ report.source.level }}</span>
            </div>
            <p>{{ report.source.summary }}</p>
            <ul v-if="report.source.reasons?.length || report.source.counter_evidence?.length">
              <li v-for="reason in [...(report.source.reasons || []), ...(report.source.counter_evidence || [])]" :key="reason">{{ reason }}</li>
            </ul>
          </section>

          <div v-if="!report || !selectedProbe" class="empty-state">
            <span class="empty-illustration" aria-hidden="true">
              <Icon name="document" size="lg" />
            </span>
            <strong>{{ t('admin.detectionCenter.emptyReportTitle') }}</strong>
            <p>{{ t('admin.detectionCenter.emptyReport') }}</p>
            <button class="btn btn-primary empty-start" type="button" :disabled="running || !selectedModel" @click="runDetection">
              <Icon name="play" size="sm" />
              {{ t('admin.detectionCenter.start') }}
            </button>
          </div>

          <div v-else class="probe-view">
            <div class="probe-header">
              <div class="probe-heading">
                <span :class="['probe-state-icon', statusClass(selectedProbe.status)]">
                  <Icon v-if="selectedProbe.status === 'success'" name="checkCircle" size="md" />
                  <Icon v-else-if="selectedProbe.status === 'failed'" name="xCircle" size="md" />
                  <Icon v-else-if="selectedProbe.status === 'partial'" name="exclamationTriangle" size="md" />
                  <Icon v-else name="infoCircle" size="md" />
                </span>
                <div>
                  <div class="probe-title-line">
                    <h3>{{ selectedProbe.name }}</h3>
                    <span :class="['status-pill', statusClass(selectedProbe.status)]">{{ statusText(selectedProbe.status) }}</span>
                  </div>
                  <p>{{ selectedProbe.summary }}</p>
                </div>
              </div>

              <div class="confidence">
                <span>{{ t('admin.detectionCenter.confidence') }}</span>
                <strong>{{ confidenceText(selectedProbe.confidence) }}</strong>
              </div>
            </div>

            <div v-if="selectedProbe.reason_code || selectedProbe.failure_reason" class="diagnosis-card">
              <div v-if="selectedProbe.reason_code" class="diagnosis-row">
                <span>{{ t('admin.detectionCenter.reasonCode') }}</span>
                <code>{{ selectedProbe.reason_code }}</code>
              </div>
              <div v-if="selectedProbe.failure_reason" class="diagnosis-row">
                <span>{{ t('admin.detectionCenter.failureReason') }}</span>
                <p>{{ selectedProbe.failure_reason }}</p>
              </div>
            </div>

            <div class="probe-columns">
              <div class="probe-column">
                <section v-if="selectedProbe.possible_causes?.length" class="info-section">
                  <h4>{{ t('admin.detectionCenter.possibleCauses') }}</h4>
                  <ul>
                    <li v-for="item in selectedProbe.possible_causes" :key="item">{{ item }}</li>
                  </ul>
                </section>

                <section v-if="selectedProbe.recommendations?.length" class="info-section">
                  <h4>{{ t('admin.detectionCenter.recommendations') }}</h4>
                  <ul>
                    <li v-for="item in selectedProbe.recommendations" :key="item">{{ item }}</li>
                  </ul>
                </section>

                <section v-if="!selectedProbe.possible_causes?.length && !selectedProbe.recommendations?.length" class="success-note">
                  <Icon name="checkCircle" size="sm" />
                  <span>{{ selectedProbe.summary }}</span>
                </section>
              </div>

              <div class="probe-column evidence-column">
                <div class="evidence-title-row">
                  <h4>{{ t('admin.detectionCenter.evidence') }}</h4>
                  <span>{{ selectedProbe.evidence?.length || 0 }}</span>
                </div>

                <div v-if="selectedProbe.evidence?.length" class="evidence-list">
                  <article
                    v-for="(evidence, index) in selectedProbe.evidence"
                    :key="selectedProbe.id + '-' + index"
                    class="evidence-card"
                  >
                    <div class="evidence-head">
                      <strong>{{ evidence.label }}</strong>
                      <span v-if="evidence.http_status">HTTP {{ evidence.http_status }}</span>
                      <span v-if="evidence.duration_ms">{{ evidence.duration_ms }} ms</span>
                    </div>
                    <dl>
                      <template v-if="evidence.expected">
                        <dt>{{ t('admin.detectionCenter.expected') }}</dt>
                        <dd>{{ evidence.expected }}</dd>
                      </template>
                      <template v-if="evidence.actual">
                        <dt>{{ t('admin.detectionCenter.actual') }}</dt>
                        <dd>{{ evidence.actual }}</dd>
                      </template>
                    </dl>
                    <pre v-if="evidence.response_excerpt">{{ evidence.response_excerpt }}</pre>
                  </article>
                </div>
                <div v-else class="evidence-empty">{{ t('admin.detectionCenter.noEvidence') }}</div>
              </div>
            </div>
          </div>
        </article>
      </section>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import Select from '@/components/common/Select.vue'
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import detectionCenterAPI, {
  type DetectionAuthType,
  type DetectionComparison,
  type DetectionDiscoveryResponse,
  type DetectionHistoryItem,
  type DetectionMode,
  type DetectionProtocol,
  type DetectionProbeResult,
  type DetectionReport,
} from '@/api/admin/detectionCenter'

type CapabilityIcon = 'link' | 'cube' | 'document' | 'cpu' | 'refresh' | 'focus' | 'eye' | 'database' | 'clipboard'

type CapabilityRow = {
  id: string
  name: string
  icon: CapabilityIcon
  status: DetectionProbeResult['status'] | 'pending'
}

const { t } = useI18n()

const form = reactive<{
  base_url: string
  api_key: string
  protocol: DetectionProtocol
  model: string
  mode: DetectionMode
  auth_type: DetectionAuthType
  azure_api_version: string
  azure_deployment: string
  aws_region: string
  aws_access_key_id: string
  aws_secret_access_key: string
  aws_session_token: string
  bedrock_model_id: string
  source_authorization: boolean
  budget_usd: number
}>({
  base_url: '',
  api_key: '',
  protocol: 'auto',
  model: '',
  mode: 'standard',
  auth_type: 'api_key',
  azure_api_version: '',
  azure_deployment: '',
  aws_region: 'us-east-1',
  aws_access_key_id: '',
  aws_secret_access_key: '',
  aws_session_token: '',
  bedrock_model_id: '',
  source_authorization: false,
  budget_usd: 0
})

const showKey = ref(false)
const discovering = ref(false)
const running = ref(false)
const copied = ref(false)
const copiedSummary = ref(false)
const errorMessage = ref('')
const discovery = ref<DetectionDiscoveryResponse | null>(null)
const report = ref<DetectionReport | null>(null)
const selectedProbeId = ref('')
const exportFormat = ref<'json' | 'csv' | 'md' | 'pdf'>('json')
const historyItems = ref<DetectionHistoryItem[]>([])
const selectedHistoryIds = ref<string[]>([])
const historyLoading = ref(false)
const historyLoaded = ref(false)
const historyPage = ref(1)
const historyPageSize = ref(20)
const historyTotal = ref(0)
const historyPages = ref(1)
const historyProtocolDraft = ref('')
const historyModelDraft = ref('')
const historyProtocol = ref('')
const historyModel = ref('')
const historyProtocolOptions = [
  { value: 'openai', label: 'admin.detectionCenter.protocols.openai' },
  { value: 'openai_compatible', label: 'admin.detectionCenter.protocols.openaiCompatible' },
  { value: 'anthropic', label: 'admin.detectionCenter.protocols.anthropic' },
  { value: 'anthropic_compatible', label: 'admin.detectionCenter.protocols.anthropicCompatible' },
  { value: 'gemini', label: 'admin.detectionCenter.protocols.gemini' },
  { value: 'azure_openai', label: 'admin.detectionCenter.protocols.azure' },
  { value: 'bedrock_runtime', label: 'admin.detectionCenter.protocols.bedrockRuntime' },
  { value: 'bedrock_mantle', label: 'admin.detectionCenter.protocols.bedrockMantle' },
]
const comparing = ref(false)
const comparison = ref<DetectionComparison | null>(null)
let runController: AbortController | null = null

const busy = computed(() => discovering.value || running.value)
const isBedrockProtocol = computed(() => form.protocol === 'bedrock_runtime' || form.protocol === 'bedrock_mantle')
const selectedModel = computed({
  get: () => isBedrockProtocol.value ? form.bedrock_model_id : form.model,
  set: (value: string) => {
    form.model = value
    if (isBedrockProtocol.value) form.bedrock_model_id = value
  },
})
const canDiscover = computed(() => Boolean(form.base_url.trim() && (form.auth_type === 'aws_sigv4' ? form.aws_access_key_id.trim() && form.aws_secret_access_key.trim() : form.api_key.trim())))
const filteredModels = computed(() => discovery.value?.models ?? [])
const estimatedCostText = computed(() => report.value?.estimated_cost_usd ? t('admin.detectionCenter.estimatedCost', { cost: report.value.estimated_cost_usd.toFixed(2) }) : '')
const costHintText = computed(() => {
  if (estimatedCostText.value) return estimatedCostText.value
  let estimate = form.mode === 'standard' ? 0.01 : 0.08
  if (form.protocol === 'auto') estimate *= 3
  if (isBedrockProtocol.value) estimate *= 1.2
  return t('admin.detectionCenter.estimatedCost', { cost: estimate.toFixed(2) })
})

const placeholderCapabilities = computed<CapabilityRow[]>(() => [
  { id: 'placeholder-basic', name: t('admin.detectionCenter.capabilities.basic'), icon: 'link', status: 'pending' },
  { id: 'placeholder-models', name: t('admin.detectionCenter.capabilities.models'), icon: 'cube', status: 'pending' },
  { id: 'placeholder-text', name: t('admin.detectionCenter.capabilities.text'), icon: 'document', status: 'pending' },
  { id: 'placeholder-multi', name: t('admin.detectionCenter.capabilities.multiTurn'), icon: 'cpu', status: 'pending' },
  { id: 'placeholder-stream', name: t('admin.detectionCenter.capabilities.streaming'), icon: 'refresh', status: 'pending' },
  { id: 'placeholder-tools', name: t('admin.detectionCenter.capabilities.tools'), icon: 'focus', status: 'pending' },
  { id: 'placeholder-vision', name: t('admin.detectionCenter.capabilities.vision'), icon: 'eye', status: 'pending' },
])

const capabilityRows = computed<CapabilityRow[]>(() => {
  if (!report.value) return placeholderCapabilities.value
  return report.value.probes.map(probe => ({
    id: probe.id,
    name: probe.name,
    icon: capabilityIcon(probe.category),
    status: probe.status,
  }))
})

const selectedProbe = computed(() => {
  if (!report.value?.probes.length) return null
  return report.value.probes.find(probe => probe.id === selectedProbeId.value) ?? report.value.probes[0]
})

const summaryStats = computed(() => {
  const summary = report.value?.summary
  if (!summary) return { success: 0, failed: 0, partial: 0, inconclusive: 0, unavailable: 0 }
  return {
    success: summary.success,
    failed: summary.failed,
    partial: summary.partial,
    inconclusive: summary.inconclusive,
    unavailable: summary.not_applicable + summary.unavailable,
  }
})

function clearDiscovery() {
  discovery.value = null
  report.value = null
  selectedProbeId.value = ''
  form.model = ''
  if (!isBedrockProtocol.value) form.bedrock_model_id = ''
}

function formatDate(value: string) {
  try { return new Date(value).toLocaleString() } catch { return value }
}

function sourceText(level?: string) {
  return level ? t('admin.detectionCenter.sourceLevels.' + level) : t('admin.detectionCenter.sourceLevels.unknown')
}

function sourceClass(level?: string) {
  return level === 'verified_official' ? 'status-success' : level === 'endpoint_verified' ? 'status-info' : 'status-inconclusive'
}

function connectionPayload() {
  return {
    base_url: form.base_url,
    api_key: form.api_key,
    protocol: form.protocol,
    auth_type: form.auth_type,
    azure_api_version: form.azure_api_version,
    azure_deployment: form.azure_deployment,
    aws_region: form.aws_region,
    aws_access_key_id: form.aws_access_key_id,
    aws_secret_access_key: form.aws_secret_access_key,
    aws_session_token: form.aws_session_token,
    bedrock_model_id: form.bedrock_model_id,
  }
}

function selectCapability(id: string) {
  if (!report.value) return
  selectedProbeId.value = id
}

function capabilityIcon(category: string): CapabilityIcon {
  const value = category.toLowerCase()
  if (value.includes('stream')) return 'refresh'
  if (value.includes('tool')) return 'focus'
  if (value.includes('structured')) return 'document'
  if (value.includes('cache')) return 'database'
  if (value.includes('citation')) return 'document'
  if (value.includes('reason')) return 'cpu'
  if (value.includes('context')) return 'clipboard'
  return 'link'
}

function statusText(status: string) {
  const known = ['success', 'failed', 'partial', 'inconclusive', 'not_applicable', 'unavailable']
  return known.includes(status) ? t('admin.detectionCenter.status.' + status) : status
}

function statusClass(status: string) {
  return 'status-' + status.replace(/_/g, '-')
}

function confidenceText(value: number) {
  return Math.round(Math.min(1, Math.max(0, value)) * 100) + '%'
}

async function discoverModels() {
  if (!canDiscover.value) {
    errorMessage.value = t('admin.detectionCenter.errors.required')
    return
  }

  discovering.value = true
  errorMessage.value = ''
  report.value = null
  selectedProbeId.value = ''
  form.model = ''

  try {
    discovery.value = await detectionCenterAPI.discover(connectionPayload())

    if (discovery.value.models.length === 1) {
      form.model = discovery.value.models[0].id
    }
  } catch (error) {
    discovery.value = null
    errorMessage.value = error instanceof Error ? error.message : t('admin.detectionCenter.errors.discoverFailed')
  } finally {
    discovering.value = false
  }
}

async function runDetection() {
  if (!selectedModel.value) {
    errorMessage.value = t('admin.detectionCenter.errors.modelRequired')
    return
  }

  running.value = true
  errorMessage.value = ''
  copied.value = false
  runController?.abort()
  runController = new AbortController()

  try {
    if (isBedrockProtocol.value) form.bedrock_model_id = selectedModel.value
    report.value = await detectionCenterAPI.run({
      ...connectionPayload(),
      model: selectedModel.value,
      mode: form.mode,
      source_authorization: form.source_authorization || form.mode === 'source',
      budget_usd: form.budget_usd || undefined,
    }, runController.signal)

    const preferred = report.value.probes.find(probe => probe.status === 'failed')
      ?? report.value.probes.find(probe => probe.status === 'inconclusive')
      ?? report.value.probes.find(probe => probe.status === 'partial')
      ?? report.value.probes.find(probe => probe.status === 'unavailable')
      ?? report.value.probes[0]

    selectedProbeId.value = preferred?.id ?? ''
  } catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') return
    if (error instanceof Error && error.name === 'CanceledError') return
    errorMessage.value = error instanceof Error ? error.message : t('admin.detectionCenter.errors.runFailed')
  } finally {
    runController = null
    running.value = false
  }
}

function cancelDetection() {
  runController?.abort()
}

async function copyReport() {
  if (!report.value) return
  try {
    await navigator.clipboard.writeText(JSON.stringify(report.value, null, 2))
    copied.value = true
    window.setTimeout(() => {
      copied.value = false
    }, 1500)
  } catch {
    errorMessage.value = t('admin.detectionCenter.errors.clipboardFailed')
  }
}

async function copySummary() {
  if (!report.value) return
  const source = report.value.source
  const summary = [
    `report_id: ${report.value.report_id}`,
    `protocol: ${report.value.protocol}`,
    `model: ${report.value.model}`,
    `mode: ${report.value.mode}`,
    `source_level: ${source?.level ?? 'unknown'}`,
    `source_summary: ${source?.summary ?? ''}`,
    `passed: ${report.value.summary.success}`,
    `failed: ${report.value.summary.failed}`,
    `partial: ${report.value.summary.partial}`,
    `inconclusive: ${report.value.summary.inconclusive}`,
    `unavailable: ${report.value.summary.unavailable + report.value.summary.not_applicable}`
  ].join('\n')
  try {
    await navigator.clipboard.writeText(summary)
    copiedSummary.value = true
    window.setTimeout(() => { copiedSummary.value = false }, 1500)
  } catch {
    errorMessage.value = t('admin.detectionCenter.errors.clipboardFailed')
  }
}

function saveBlob(blob: Blob, filename: string) {
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  document.body.appendChild(link)
  link.click()
  link.remove()
  URL.revokeObjectURL(url)
}

async function downloadReport() {
  if (!report.value) return
  try {
    const format = exportFormat.value
    const body = await detectionCenterAPI.exportReport(report.value.report_id, format)
    saveBlob(body, 'detection-report-' + report.value.report_id + '.' + (format === 'md' ? 'md' : format))
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : t('admin.detectionCenter.errors.exportFailed')
  }
}

async function loadHistory(page = historyPage.value) {
  if (historyLoading.value) return
  historyLoading.value = true
  errorMessage.value = ''
  try {
    const result = await detectionCenterAPI.history({
      page,
      page_size: historyPageSize.value,
      protocol: historyProtocol.value || undefined,
      model: historyModel.value || undefined,
    })
    historyItems.value = result.items ?? []
    historyPage.value = result.page
    historyPageSize.value = result.page_size
    historyPages.value = result.pages
    historyTotal.value = result.total
    historyLoaded.value = true
    // Keep cross-page selections only while they can still be compared.
    // Changing filters clears selection explicitly in applyHistoryFilters().
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : t('admin.detectionCenter.errors.historyFailed')
  } finally {
    historyLoading.value = false
  }
}

function applyHistoryFilters() {
  historyProtocol.value = historyProtocolDraft.value
  historyModel.value = historyModelDraft.value
  selectedHistoryIds.value = []
  comparison.value = null
  void loadHistory(1)
}

function changeHistoryPageSize() {
  void loadHistory(1)
}

function goToHistoryPage(page: number) {
  if (page < 1 || page > historyPages.value || historyLoading.value) return
  void loadHistory(page)
}

async function openHistory(reportId: string) {
  try {
    report.value = await detectionCenterAPI.getHistory(reportId)
    selectedProbeId.value = report.value.probes[0]?.id ?? ''
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : t('admin.detectionCenter.errors.historyFailed')
  }
}

function toggleHistory(reportId: string) {
  selectedHistoryIds.value = selectedHistoryIds.value.includes(reportId)
    ? selectedHistoryIds.value.filter(id => id !== reportId)
    : [...selectedHistoryIds.value, reportId].slice(-5)
}

async function compareHistory() {
  if (selectedHistoryIds.value.length < 2) return
  comparing.value = true
  try {
    comparison.value = await detectionCenterAPI.compare(selectedHistoryIds.value)
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : t('admin.detectionCenter.errors.historyFailed')
  } finally {
    comparing.value = false
  }
}

async function exportHistory(reportId: string, format: 'json' | 'csv' | 'md' | 'pdf') {
  try {
    const body = await detectionCenterAPI.exportReport(reportId, format)
    saveBlob(body, 'detection-report-' + reportId + '.' + (format === 'md' ? 'md' : format))
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : t('admin.detectionCenter.errors.exportFailed')
  }
}
</script>

<style scoped>
.detection-center {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 16px;
  padding-bottom: 28px;
}

.page-hero {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 12px;
  padding: 2px 0 6px;
}

.page-heading {
  min-width: 0;
  flex: 1;
}

.workflow {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 14px;
  margin: 0 0 0 auto;
  padding: 0;
  list-style: none;
}

.workflow li {
  display: flex;
  align-items: center;
  gap: 7px;
  color: var(--color-text-muted);
  font-size: 12px;
  white-space: nowrap;
}

.workflow li > span {
  display: inline-flex;
  height: 26px;
  width: 26px;
  align-items: center;
  justify-content: center;
  border: 1px solid var(--color-border);
  border-radius: 8px;
  background: var(--color-surface);
  font-variant-numeric: tabular-nums;
}

.workflow .is-complete > span {
  border-color: var(--color-primary-border);
  background: var(--color-primary-soft);
  color: var(--color-primary);
}

.page-icon {
  display: inline-flex;
  height: 48px;
  width: 48px;
  flex: 0 0 48px;
  align-items: center;
  justify-content: center;
  border: 1px solid var(--color-primary-border);
  border-radius: 14px;
  background: var(--color-primary-soft);
  color: var(--color-primary);
  box-shadow: var(--shadow-xs);
}

.page-hero h1 {
  margin: 0;
  color: var(--color-text-primary);
  font-size: 24px;
  font-weight: 700;
  line-height: 1.35;
}

.page-hero p {
  margin: 6px 0 0;
  color: var(--color-text-secondary);
  font-size: 13px;
}

.panel {
  border: 1px solid var(--color-border);
  min-width: 0;
  border-radius: 16px;
  background: var(--color-surface);
  box-shadow: var(--shadow-xs);
}

.config-panel {
  padding: 20px;
}

.config-heading {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  padding-bottom: 18px;
  border-bottom: 1px solid var(--color-border-subtle);
}

.panel-description {
  margin: 4px 0 0;
  color: var(--color-text-muted);
  font-size: 12px;
  line-height: 1.6;
}

.security-badge {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  gap: 5px;
  border: 1px solid var(--color-border-subtle);
  border-radius: 7px;
  background: var(--color-surface-soft);
  padding: 5px 8px;
  color: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-size: 12px;
}

.panel-title {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 9px;
}

.panel-title-icon {
  display: inline-flex;
  height: 30px;
  width: 30px;
  flex: 0 0 30px;
  align-items: center;
  justify-content: center;
  border-radius: 9px;
  background: var(--color-primary-soft);
  color: var(--color-primary);
}

.panel-title h2 {
  margin: 0;
  color: var(--color-text-primary);
  font-size: 16px;
  font-weight: 650;
  line-height: 1.5;
}

.config-grid {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: 14px 16px;
  margin-top: 16px;
}

.config-group-heading {
  display: flex;
  min-width: 0;
  grid-column: 1 / -1;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 4px 16px;
}

.config-group-heading h3 {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: 13px;
  font-weight: 600;
}

.config-group-heading > span {
  color: var(--color-text-muted);
  font-size: 12px;
  line-height: 1.6;
}

.config-group-divider {
  margin-top: 4px;
  border-top: 1px solid var(--color-border-subtle);
  padding-top: 16px;
}

.field {
  display: flex;
  min-width: 0;
  grid-column: span 2;
  flex-direction: column;
  gap: 7px;
}

.field-half {
  grid-column: span 3;
}

.field > span {
  color: var(--color-text-primary);
  font-size: 13px;
  font-weight: 550;
  line-height: 1.5;
}

.checkbox-field {
  grid-column: 1 / -1;
  flex-direction: row;
  align-items: flex-start;
  gap: 10px;
  border: 1px solid var(--color-border-subtle);
  border-radius: 10px;
  background: var(--color-surface-soft);
  padding: 11px 12px;
  cursor: pointer;
}

.checkbox-field input,
.history-row > input {
  height: 16px;
  width: 16px;
  flex: 0 0 16px;
  margin-top: 2px;
  accent-color: var(--color-primary);
}

.checkbox-field > span {
  color: var(--color-text-secondary);
  font-size: 12px;
  font-weight: 400;
  line-height: 1.65;
}

.field em {
  color: var(--color-danger);
  font-style: normal;
}

.control-shell {
  display: flex;
  min-width: 0;
  min-height: 38px;
  align-items: center;
  gap: 8px;
  border: 1px solid var(--color-border);
  border-radius: 10px;
  background: var(--color-surface);
  padding: 0 10px;
  color: var(--color-text-muted);
  transition: border-color var(--motion-fast) var(--ease-standard), box-shadow var(--motion-fast) var(--ease-standard);
}

.control-shell:hover {
  border-color: var(--color-border-strong);
}

.control-shell:has(:disabled) {
  background: var(--color-bg-subtle);
}

.control-shell:focus-within {
  border-color: var(--color-primary);
  box-shadow: 0 0 0 3px var(--color-primary-ring);
}

.control-shell input,
.control-shell :deep(.select-trigger) {
  min-width: 0;
  flex: 1;
  border: 0;
  background: transparent;
  color: var(--color-text-primary);
  width: 100%;
  min-height: 36px;
  font-size: 14px;
  outline: none;
}

.control-shell :deep(.select-trigger) {
  padding: 0;
  border-radius: 0;
  box-shadow: none;
}

.control-shell > svg {
  flex-shrink: 0;
}

.control-shell input[type='url'],
.control-shell input[type='password'],
.control-shell input[type='number'] {
  font-family: var(--font-mono);
  font-size: 13px;
}

.control-shell input:disabled,
.control-shell :deep(.select-trigger:disabled) {
  color: var(--color-text-muted);
  cursor: not-allowed;
  opacity: 1;
}

.control-shell input::placeholder {
  color: var(--color-text-muted);
}

.icon-action,
.mini-action {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--color-text-muted);
}

.icon-action {
  height: 30px;
  width: 30px;
  flex: 0 0 30px;
}

.icon-action:hover:not(:disabled),
.mini-action:hover {
  background: var(--color-surface-soft);
  color: var(--color-primary);
}

.config-actions {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
  flex-shrink: 0;
  flex-wrap: wrap;
}

.config-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  margin: 18px -20px -20px;
  border-top: 1px solid var(--color-border-subtle);
  border-radius: 0 0 16px 16px;
  background: var(--color-bg-subtle);
  padding: 14px 20px;
}

.config-meta {
  display: flex;
  min-width: 0;
  max-width: 620px;
  flex-direction: column;
  gap: 5px;
  color: var(--color-text-muted);
  font-size: 12px;
  line-height: 1.6;
}

.security-notice {
  display: flex;
  align-items: flex-start;
  gap: 6px;
}

.security-notice > svg {
  flex-shrink: 0;
  margin-top: 3px;
}

.cost-note {
  padding-left: 18px;
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
}

.btn {
  display: inline-flex;
  min-height: 38px;
  align-items: center;
  justify-content: center;
  gap: 8px;
  border: 1px solid transparent;
  border-radius: 10px;
  padding: 0 14px;
  font-size: 13px;
  font-weight: 600;
  transition:
    transform var(--motion-fast) var(--ease-standard),
    background-color var(--motion-fast) var(--ease-standard),
    border-color var(--motion-fast) var(--ease-standard);
}

.btn-secondary {
  border-color: var(--color-border);
  background: var(--color-surface);
  color: var(--color-text-secondary);
}

.btn-secondary:hover:not(:disabled) {
  border-color: var(--color-primary-border);
  color: var(--color-primary);
}

.btn-primary {
  border-color: var(--color-primary);
  background: var(--color-primary);
  color: white;
  box-shadow: var(--shadow-xs);
}

.btn-primary:hover:not(:disabled) {
  background: var(--color-primary-hover);
}

.btn:hover:not(:disabled) {
  transform: translateY(-1px);
}

.btn:disabled,
.icon-action:disabled {
  cursor: not-allowed;
  opacity: 0.5;
}

.inline-error {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 12px;
  border: 1px solid color-mix(in srgb, var(--color-danger) 28%, var(--color-border));
  border-radius: 9px;
  background: color-mix(in srgb, var(--color-danger) 7%, var(--color-surface));
  padding: 9px 11px;
  color: var(--color-danger);
  font-size: 13px;
}

.inline-error button {
  display: inline-flex;
  margin-left: auto;
  border: 0;
  background: transparent;
  color: inherit;
}

.summary-row {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: 12px;
}

.summary-card {
  position: relative;
  display: flex;
  min-width: 0;
  min-height: 86px;
  align-items: center;
  gap: 12px;
  overflow: hidden;
  border: 1px solid var(--color-border);
  border-radius: 16px;
  background: var(--color-surface);
  padding: 16px;
  box-shadow: var(--shadow-xs);
}

.summary-status-icon {
  position: relative;
  z-index: 2;
  display: inline-flex;
  height: 38px;
  width: 38px;
  flex: 0 0 38px;
  align-items: center;
  justify-content: center;
  border-radius: 11px;
  background: color-mix(in srgb, var(--summary-color) 10%, var(--color-surface));
  color: var(--summary-color);
}

.summary-copy {
  position: relative;
  z-index: 2;
  min-width: 0;
}

.summary-copy strong {
  display: block;
  color: var(--color-text-primary);
  font-size: 24px;
  font-weight: 650;
  line-height: 1;
  font-variant-numeric: tabular-nums;
}

.summary-copy span {
  display: block;
  margin-top: 6px;
  color: var(--color-text-secondary);
  font-size: 12px;
  line-height: 1.5;
}

.summary-success { --summary-color: var(--color-success); }
.summary-failed { --summary-color: var(--color-danger); }
.summary-partial,
.summary-inconclusive { --summary-color: var(--color-warning); }
.summary-unavailable { --summary-color: var(--color-text-muted); }

.results-grid {
  display: grid;
  grid-template-columns: minmax(260px, 0.65fr) minmax(0, 1.65fr);
  gap: 16px;
  align-items: start;
}

.capability-panel,
.detail-panel {
  min-height: 390px;
  padding: 0;
  overflow: hidden;
}

.result-panel-head {
  display: flex;
  min-height: 60px;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  border-bottom: 1px solid var(--color-border-subtle);
  padding: 12px 18px;
}

.history-panel .result-panel-head {
  border-bottom: 0;
}

.history-heading {
  display: flex;
  min-width: 0;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 18px;
}

.history-filters {
  display: flex;
  flex-wrap: wrap;
  align-items: end;
  gap: 10px;
  padding: 0 18px 14px;
}
.history-filter-field {
  display: flex;
  flex-direction: column;
  gap: 5px;
  min-width: 140px;
  font-size: 12px;
  color: var(--color-text-secondary);
}
.history-model-filter { flex: 1; min-width: 170px; }
.history-filter-field input,
.history-filter-field :deep(.select-trigger) {
  height: 38px;
  min-width: 0;
  width: 100%;
  border: 1px solid var(--color-border);
  border-radius: 8px;
  padding: 0 10px;
  background: var(--color-surface);
  color: var(--color-text-primary);
  font-size: 13px;
}
.history-filter-field input:focus-visible,
.history-filter-field :deep(.select-trigger:focus-visible) {
  outline: 2px solid var(--color-primary);
  outline-offset: 1px;
}
.history-meta-summary, .history-pagination {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 12px;
  padding: 10px 18px;
  border-top: 1px solid var(--color-border-subtle);
  color: var(--color-text-muted);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}
.history-pagination { justify-content: center; }
@media (max-width: 720px) {
  .history-filters { flex-direction: column; align-items: stretch; }
  .history-filter-field, .history-model-filter { width: 100%; }
}

.history-list {
  display: grid;
  gap: 8px;
  border-top: 1px solid var(--color-border-subtle);
  padding: 14px 18px;
}

.history-row {
  display: grid;
  min-width: 0;
  grid-template-columns: auto minmax(0, 1fr) auto auto;
  gap: 10px;
  align-items: center;
  border: 1px solid var(--color-border-subtle);
  border-radius: 10px;
  background: var(--color-surface);
  padding: 8px 10px;
}

.history-main {
  display: flex;
  min-width: 0;
  flex-direction: column;
  align-items: flex-start;
  border: 0;
  background: transparent;
  color: inherit;
  text-align: left;
}

.history-id,
.history-meta {
  min-width: 0;
  max-width: 100%;
  overflow-wrap: anywhere;
}

.history-id {
  color: var(--color-text-primary);
  font-family: var(--font-mono);
  font-size: 13px;
}

.history-meta {
  margin-top: 3px;
  color: var(--color-text-muted);
  font-size: 12px;
}

.history-empty {
  margin: 0;
  padding: 0;
  color: var(--color-text-muted);
  font-size: 13px;
}

.comparison-output {
  max-height: 220px;
  margin: 0 18px 16px;
  overflow: auto;
  border-radius: 10px;
  background: var(--color-bg-deep);
  padding: 10px;
  color: var(--color-text-secondary);
  font-size: 12px;
  line-height: 1.5;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.count-text,
.empty-status {
  color: var(--color-text-muted);
  font-size: 12px;
}

.capability-list {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 8px;
}

.capability-row {
  display: grid;
  width: 100%;
  min-height: 44px;
  grid-template-columns: 28px minmax(0, 1fr) 26px;
  gap: 9px;
  align-items: center;
  border: 0;
  border-radius: 8px;
  background: transparent;
  padding: 8px 10px;
  text-align: left;
  transition: background-color var(--motion-fast) var(--ease-standard);
}

.capability-row:last-child {
  border-bottom: 0;
}

.capability-row:not(.disabled):hover {
  background: var(--color-surface-soft);
}

.capability-row.active {
  background: var(--color-primary-soft);
  box-shadow: inset 2px 0 0 var(--color-primary);
}

.capability-row.active .capability-row-icon,
.capability-row.active .capability-name {
  color: var(--color-primary);
}

.capability-row.disabled {
  cursor: default;
}

.capability-row-icon {
  display: inline-flex;
  height: 28px;
  width: 28px;
  align-items: center;
  justify-content: center;
  border-radius: 8px;
  color: var(--color-text-secondary);
}

.capability-name {
  min-width: 0;
  color: var(--color-text-primary);
  font-size: 13px;
  font-weight: 500;
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.pending-dot,
.status-dot {
  display: inline-flex;
  height: 24px;
  width: 24px;
  align-items: center;
  justify-content: center;
  justify-self: end;
  border-radius: 999px;
}

.pending-dot {
  background: var(--color-surface-soft);
  color: var(--color-text-muted);
}

.status-success { color: var(--color-success); }
.status-failed { color: var(--color-danger); }
.status-partial,
.status-inconclusive { color: var(--color-warning); }
.status-info { color: var(--color-info); }
.status-not-applicable,
.status-unavailable { color: var(--color-text-muted); }

.detail-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
}

.source-conclusion {
  margin: 12px 16px 0;
  border: 1px solid currentColor;
  border-radius: 12px;
  background: var(--color-surface-soft);
  padding: 11px 12px;
}

.source-conclusion.status-success { color: var(--color-success); }
.source-conclusion.status-info { color: var(--color-info); }
.source-conclusion.status-inconclusive { color: var(--color-warning); }

.source-conclusion-head {
  display: flex;
  min-width: 0;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.source-conclusion-head > div {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 3px;
}

.source-conclusion-label {
  color: var(--color-text-muted);
  font-size: 12px;
  font-weight: 700;
  text-transform: uppercase;
  letter-spacing: normal;
}

.source-conclusion strong {
  color: currentColor;
  font-size: 12px;
}

.source-conclusion p {
  margin: 7px 0 0;
  color: var(--color-text-secondary);
  font-size: 12px;
  line-height: 1.55;
}

.source-conclusion ul {
  margin: 7px 0 0;
  padding-left: 16px;
  color: var(--color-text-secondary);
  font-size: 12px;
  line-height: 1.55;
}

.mini-action {
  height: 28px;
  width: 28px;
}

.empty-state {
  display: flex;
  min-height: 328px;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 28px;
  text-align: center;
}

.empty-illustration {
  position: relative;
  display: inline-flex;
  height: 60px;
  width: 60px;
  align-items: center;
  justify-content: center;
  border: 1px solid var(--color-primary-border);
  border-radius: 16px;
  background: var(--color-primary-soft);
  color: var(--color-primary);
}

.empty-illustration :deep(svg) {
  position: relative;
  z-index: 2;
}

.empty-state strong {
  margin-top: 18px;
  color: var(--color-text-primary);
  font-size: 16px;
  font-weight: 600;
}

.empty-state p {
  max-width: 360px;
  margin: 6px 0 0;
  color: var(--color-text-muted);
  font-size: 13px;
  line-height: 1.8;
}

.empty-start {
  min-height: 38px;
  margin-top: 16px;
  padding: 0 16px;
}

.probe-view {
  padding: 16px;
}

.probe-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 14px;
}

.probe-heading {
  display: flex;
  min-width: 0;
  gap: 10px;
}

.probe-heading > div {
  min-width: 0;
  overflow-wrap: anywhere;
}

.probe-state-icon {
  display: inline-flex;
  height: 40px;
  width: 40px;
  flex: 0 0 40px;
  align-items: center;
  justify-content: center;
  border-radius: 12px;
  background: var(--color-surface-soft);
}

.probe-title-line {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.probe-title-line h3 {
  margin: 0;
  color: var(--color-text-primary);
  font-size: 15px;
}

.probe-heading p {
  margin: 5px 0 0;
  color: var(--color-text-secondary);
  font-size: 13px;
  line-height: 1.55;
}

.status-pill {
  display: inline-flex;
  min-height: 24px;
  align-items: center;
  border: 1px solid currentColor;
  border-radius: 999px;
  padding: 2px 8px;
  font-size: 12px;
  font-weight: 550;
  overflow-wrap: anywhere;
}

.confidence {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  flex-shrink: 0;
  color: var(--color-text-muted);
  font-size: 12px;
}

.confidence strong {
  color: var(--color-text-primary);
  font-size: 17px;
}

.diagnosis-card {
  margin-top: 14px;
  border: 1px solid var(--color-border);
  border-radius: 10px;
  background: var(--color-surface-soft);
  padding: 4px 10px;
}

.diagnosis-row {
  display: grid;
  grid-template-columns: 78px minmax(0, 1fr);
  gap: 10px;
  border-bottom: 1px solid var(--color-border-subtle);
  padding: 8px 0;
}

.diagnosis-row:last-child {
  border-bottom: 0;
}

.diagnosis-row > span {
  color: var(--color-text-muted);
  font-size: 12px;
  font-weight: 700;
}

.diagnosis-row code,
.diagnosis-row p {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: 12px;
  line-height: 1.55;
  overflow-wrap: anywhere;
}

.probe-columns {
  display: grid;
  grid-template-columns: minmax(0, 0.85fr) minmax(0, 1.15fr);
  gap: 14px;
  margin-top: 14px;
}

.probe-column {
  min-width: 0;
}

.evidence-column {
  border-left: 1px solid var(--color-border-subtle);
  padding-left: 14px;
}

.info-section + .info-section {
  margin-top: 14px;
}

.info-section h4,
.evidence-title-row h4 {
  margin: 0;
  color: var(--color-text-primary);
  font-size: 13px;
}

.info-section ul {
  margin: 7px 0 0;
  padding-left: 16px;
  color: var(--color-text-secondary);
  font-size: 12px;
  line-height: 1.7;
}

.success-note {
  display: flex;
  align-items: flex-start;
  gap: 7px;
  border-radius: 10px;
  background: color-mix(in srgb, var(--color-success) 7%, var(--color-surface));
  padding: 10px;
  color: var(--color-success);
  font-size: 12px;
  line-height: 1.6;
}

.evidence-title-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.evidence-title-row span {
  display: inline-flex;
  min-width: 22px;
  height: 22px;
  align-items: center;
  justify-content: center;
  border-radius: 999px;
  background: var(--color-surface-soft);
  color: var(--color-text-muted);
  font-size: 12px;
}

.evidence-list {
  display: grid;
  gap: 8px;
  margin-top: 8px;
}

.evidence-card {
  border: 1px solid var(--color-border);
  border-radius: 10px;
  background: var(--color-surface-soft);
  padding: 9px;
}

.evidence-head {
  display: flex;
  min-width: 0;
  flex-wrap: wrap;
  align-items: center;
  gap: 7px;
}

.evidence-head strong {
  margin-right: auto;
  color: var(--color-text-primary);
  font-size: 12px;
}

.evidence-head span {
  color: var(--color-text-muted);
  font-size: 12px;
}

.evidence-card dl {
  display: grid;
  grid-template-columns: 48px minmax(0, 1fr);
  gap: 6px 8px;
  margin: 8px 0 0;
}

.evidence-card dt {
  color: var(--color-text-muted);
  font-size: 12px;
  font-weight: 700;
}

.evidence-card dd {
  min-width: 0;
  margin: 0;
  color: var(--color-text-secondary);
  font-size: 12px;
  line-height: 1.55;
  overflow-wrap: anywhere;
}

.evidence-card pre {
  max-height: 170px;
  margin: 8px 0 0;
  overflow: auto;
  border-radius: 8px;
  background: var(--color-bg-deep);
  padding: 8px;
  color: var(--color-text-primary);
  font-size: 12px;
  line-height: 1.55;
  white-space: pre-wrap;
  word-break: break-word;
}

.evidence-empty {
  margin-top: 8px;
  border: 1px dashed var(--color-border);
  border-radius: 10px;
  padding: 20px;
  color: var(--color-text-muted);
  font-size: 12px;
  text-align: center;
}

.spinner,
.spinning {
  animation: spin 0.8s linear infinite;
}

.spinner {
  display: inline-block;
  height: 13px;
  width: 13px;
  border: 2px solid currentColor;
  border-right-color: transparent;
  border-radius: 50%;
}

@keyframes spin {
  to { transform: rotate(360deg); }
}

button:focus-visible,
.export-format:focus-visible,
input[type='checkbox']:focus-visible {
  outline: 2px solid var(--color-primary);
  outline-offset: 3px;
}

@media (max-width: 1180px) {
  .workflow {
    width: 100%;
    margin: 4px 0 0;
  }

  .config-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .field,
  .field-half {
    grid-column: span 1;
  }

  .summary-row {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }

  .results-grid {
    grid-template-columns: 1fr;
  }

  .capability-panel {
    min-height: 0;
  }

  .capability-list {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (min-width: 721px) and (max-width: 1024px) {
  .detection-center {
    padding-right: 2px;
    padding-left: 2px;
  }

  .config-footer {
    align-items: flex-start;
  }
}

@media (max-width: 720px) {
  .page-hero h1 {
    font-size: 24px;
  }

  .page-icon {
    height: 48px;
    width: 48px;
    flex-basis: 48px;
  }

  .config-panel {
    padding: 16px;
  }

  .config-grid {
    grid-template-columns: 1fr;
  }

  .summary-row {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px;
  }

  .summary-card {
    min-height: 80px;
    gap: 10px;
    padding: 12px;
  }

  .summary-card:last-child {
    grid-column: 1 / -1;
  }

  .config-footer {
    flex-direction: column;
    align-items: stretch;
    margin: 16px -16px -16px;
    padding: 16px;
  }

  .config-actions {
    flex-direction: column;
  }

  .btn {
    width: 100%;
    min-height: 44px;
  }

  .history-panel .btn {
    width: auto;
  }

  .history-panel .result-panel-head {
    flex-wrap: nowrap;
  }

  .history-heading {
    flex: 1;
  }

  .history-empty {
    padding-left: 39px;
  }

  .history-panel .compact-btn {
    flex-shrink: 0;
    padding: 0 10px;
  }

  .control-shell,
  .control-shell input,
  .control-shell :deep(.select-trigger) {
    min-height: 44px;
  }

  .icon-action {
    height: 44px;
    width: 40px;
    flex-basis: 40px;
  }

  .mini-action {
    height: 44px;
    width: 44px;
  }

  .workflow {
    justify-content: space-between;
    gap: 6px;
  }

  .config-heading {
    gap: 10px;
  }

  .config-heading .panel-title {
    align-items: flex-start;
  }

  .security-badge {
    padding: 4px 6px;
  }

  .capability-list {
    grid-template-columns: 1fr;
  }

  .capability-row {
    min-height: 48px;
  }

  .probe-header {
    flex-direction: column;
  }

  .history-row {
    grid-template-columns: auto minmax(0, 1fr) auto;
  }

  .history-row > .status-pill {
    grid-column: 2;
    justify-self: start;
  }

  .history-row > .mini-action {
    grid-column: 3;
    grid-row: 1 / span 2;
  }

  .confidence {
    align-items: flex-start;
  }

  .probe-columns {
    grid-template-columns: 1fr;
  }

  .evidence-column {
    border-left: 0;
    border-top: 1px solid var(--color-border-subtle);
    padding-top: 14px;
    padding-left: 0;
  }
}

@media (prefers-reduced-motion: reduce) {
  .btn,
  .capability-row,
  .control-shell {
    transition-duration: 0.01ms;
  }

  .spinner,
  .spinning {
    animation-duration: 1.6s;
  }
}
</style>
