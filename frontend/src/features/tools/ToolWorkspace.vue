<template>
  <section class="tool-workspace" :class="{ 'tool-workspace--diff': tool === 'diff' }" :aria-labelledby="`tool-title-${tool}`">
    <header class="tool-workspace__header">
      <span class="tool-workspace__icon" aria-hidden="true"><Icon :name="definition.icon" size="lg" /></span>
      <div class="tool-workspace__heading">
        <span class="tool-workspace__eyebrow">{{ label('tools.workspace.eyebrow', 'TOOLBOX') }}</span>
        <h1 :id="`tool-title-${tool}`">{{ label(definition.titleKey, tool) }}</h1>
        <p>{{ label(definition.descriptionKey, label('tools.workspace.localOnly', 'Runs locally in this browser.')) }}</p>
      </div>
      <div class="tool-workspace__badges">
        <span><Icon name="shield" size="sm" aria-hidden="true" />{{ categoryLabel }}</span>
        <span><Icon name="terminal" size="sm" aria-hidden="true" />{{ label('tools.workspace.localBadge', 'Local') }}</span>
        <span><Icon name="lock" size="sm" aria-hidden="true" />{{ label('tools.workspace.privacyBadge', 'Private') }}</span>
      </div>
    </header>
    <p v-if="noticeKey" class="tool-workspace__notice" role="note">{{ label(noticeKey, '') }}</p>

    <div class="tool-workspace__grid">
      <form class="tool-panel tool-panel--input" :aria-busy="isRunning" @submit.prevent="runTool">
        <div class="tool-panel__header">
          <div class="tool-panel__title">
            <span class="tool-panel__step">1</span>
            <div>
              <h2>{{ label('tools.workspace.input', 'Input') }}</h2>
              <p>{{ label('tools.workspace.inputHint', 'Configure the values used by this tool.') }}</p>
            </div>
          </div>
          <button type="button" class="tool-button tool-button--ghost" @click="resetTool"><Icon name="refresh" size="sm" aria-hidden="true" />{{ label('tools.workspace.reset', 'Reset') }}</button>
        </div>

        <div class="tool-form-fields">
        <template v-if="tool === 'totp'">
          <label class="tool-field tool-field--wide"><span>{{ label('tools.workspace.secretOrUri', 'Secret or otpauth URI') }}</span><span class="tool-input-wrap"><input v-model="input" :type="showSecret ? 'text' : 'password'" autocomplete="off" spellcheck="false" class="tool-input tool-input--with-action" /><button type="button" class="tool-input-action" :aria-label="label(showSecret ? 'tools.workspace.hideValue' : 'tools.workspace.showValue', showSecret ? 'Hide value' : 'Show value')" :title="label(showSecret ? 'tools.workspace.hideValue' : 'tools.workspace.showValue', showSecret ? 'Hide value' : 'Show value')" @click="showSecret = !showSecret"><Icon :name="showSecret ? 'eyeOff' : 'eye'" size="sm" aria-hidden="true" /></button></span></label>
          <p class="tool-help">{{ label('tools.workspace.totpHint', 'Base32 secrets and otpauth://totp/... URIs are processed locally.') }}</p>
        </template>

        <template v-else-if="tool === 'password' || tool === 'random-string'">
          <label class="tool-field"><span>{{ label('tools.workspace.length', 'Length') }}</span><input v-model.number="options.length" type="number" min="1" max="8192" class="tool-input" /></label>
          <label class="tool-field"><span>{{ label('tools.workspace.batch', 'Batch') }}</span><input v-model.number="batch" type="number" min="1" max="20" class="tool-input" /></label>
          <div class="tool-checks">
            <label><input v-model="options.uppercase" type="checkbox" /> {{ label('tools.workspace.uppercase', 'Uppercase') }}</label>
            <label><input v-model="options.lowercase" type="checkbox" /> {{ label('tools.workspace.lowercase', 'Lowercase') }}</label>
            <label><input v-model="options.numbers" type="checkbox" /> {{ label('tools.workspace.numbers', 'Numbers') }}</label>
            <label><input v-model="options.symbols" type="checkbox" /> {{ label('tools.workspace.symbols', 'Symbols') }}</label>
          </div>
          <label class="tool-field"><span>{{ label('tools.workspace.customCharacters', 'Custom characters') }}</span><input v-model="options.customCharacters" type="text" class="tool-input" /></label>
          <label class="tool-field"><span>{{ label('tools.workspace.excludeCharacters', 'Exclude characters') }}</span><input v-model="options.excludeCharacters" type="text" class="tool-input" /></label>
          <p v-if="randomAlphabetSize > 0" class="tool-help tool-entropy">{{ label('tools.workspace.entropy', 'Estimated entropy') }}: {{ randomEntropyBits.toFixed(1) }} {{ label('tools.workspace.bits', 'bits') }} / {{ label('tools.workspace.strength', 'Strength') }}: {{ randomStrength }}</p>
        </template>

        <template v-else-if="tool === 'uuid'">
          <label class="tool-field"><span>{{ label('tools.workspace.variant', 'Variant') }}</span><Select v-model="uuidVariant" class="tool-select" :options="[{ value: 'v4', label: 'UUID v4' }, { value: 'v7', label: 'UUID v7' }]" /></label>
          <label class="tool-field"><span>{{ label('tools.workspace.batch', 'Batch') }}</span><input v-model.number="batch" type="number" min="1" max="100" class="tool-input" /></label>
        </template>

        <template v-else-if="tool === 'json'">
          <label class="tool-field"><span>{{ label('tools.workspace.operation', 'Operation') }}</span><Select v-model="operation" class="tool-select" :options="[{ value: 'format', label: label('tools.workspace.format', 'Format') }, { value: 'minify', label: label('tools.workspace.minify', 'Minify') }, { value: 'validate', label: label('tools.workspace.validate', 'Validate') }]" /></label>
          <label v-if="operation === 'format'" class="tool-field"><span>{{ label('tools.workspace.indent', 'Indent') }}</span><input v-model.number="indent" type="number" min="0" max="10" class="tool-input" /></label>
          <label class="tool-field tool-field--wide"><span>{{ label('tools.workspace.json', 'JSON') }}</span><textarea v-model="input" rows="12" class="tool-input tool-input--mono" /></label>
        </template>

        <template v-else-if="tool === 'json-path'">
          <label class="tool-field tool-field--wide"><span>{{ label('tools.workspace.json', 'JSON') }}</span><textarea v-model="input" rows="12" class="tool-input tool-input--mono" /></label>
          <label class="tool-field tool-field--wide"><span>{{ label('tools.workspace.jsonPathExpression', 'JSONPath expression') }}</span><input v-model="jsonPathExpression" data-testid="json-path-expression" type="text" placeholder="$.items[*].id" class="tool-input tool-input--mono" /></label>
          <p class="tool-help">{{ label('tools.workspace.jsonPathHint', 'Supports $, dot properties, quoted bracket properties, array indexes, and wildcards.') }}</p>
        </template>

        <template v-else-if="tool === 'json-to-csv'">
          <label class="tool-field tool-field--wide"><span>{{ label('tools.workspace.json', 'JSON') }}</span><textarea v-model="input" rows="12" class="tool-input tool-input--mono" /></label>
          <p class="tool-help">{{ label('tools.workspace.jsonToCsvHint', 'Paste one object or an array of objects. Nested values remain JSON in their CSV cell.') }}</p>
        </template>

        <template v-else-if="tool === 'base64'">
          <label class="tool-field"><span>{{ label('tools.workspace.operation', 'Operation') }}</span><Select v-model="operation" class="tool-select" :options="[{ value: 'encode', label: label('tools.workspace.encode', 'Encode') }, { value: 'decode', label: label('tools.workspace.decode', 'Decode') }]" /></label>
          <label class="tool-check"><input v-model="urlSafe" type="checkbox" /> {{ label('tools.workspace.base64Url', 'Base64URL alphabet') }}</label>
          <label class="tool-field tool-field--wide"><span>{{ label('tools.workspace.text', 'Text') }}</span><textarea v-model="input" rows="10" class="tool-input tool-input--mono" /></label>
        </template>

        <template v-else-if="tool === 'url'">
          <label class="tool-field"><span>{{ label('tools.workspace.operation', 'Operation') }}</span><Select v-model="operation" class="tool-select" :options="[{ value: 'encode', label: label('tools.workspace.encode', 'Encode') }, { value: 'decode', label: label('tools.workspace.decode', 'Decode') }]" /></label>
          <label class="tool-field tool-field--wide"><span>{{ label('tools.workspace.text', 'Text') }}</span><textarea v-model="input" rows="10" class="tool-input tool-input--mono" /></label>
        </template>

        <template v-else-if="tool === 'timestamp'">
          <label class="tool-field"><span>{{ label('tools.workspace.operation', 'Operation') }}</span><Select v-model="operation" class="tool-select" :options="[{ value: 'timestampToDate', label: label('tools.workspace.timestampToDate', 'Timestamp → date') }, { value: 'dateToTimestamp', label: label('tools.workspace.dateToTimestamp', 'Date → timestamp') }]" /></label>
          <label class="tool-field"><span>{{ operation === 'timestampToDate' ? label('tools.workspace.timestamp', 'Timestamp') : label('tools.workspace.dateTime', 'Date/time') }}</span><input v-model="input" :type="operation === 'timestampToDate' ? 'text' : 'datetime-local'" class="tool-input" /></label>
          <label v-if="operation === 'timestampToDate'" class="tool-field"><span>{{ label('tools.workspace.unit', 'Unit') }}</span><Select v-model="timestampUnit" class="tool-select" :options="[{ value: 'auto', label: label('tools.workspace.autoDetect', 'Auto detect') }, { value: 'seconds', label: label('tools.workspace.seconds', 'Seconds') }, { value: 'milliseconds', label: label('tools.workspace.milliseconds', 'Milliseconds') }]" /></label>
          <button type="button" class="tool-button tool-button--ghost" @click="showCurrentTimestamp"><Icon name="clock" size="sm" aria-hidden="true" />{{ label('tools.workspace.currentTimestamp', 'Use current timestamp') }}</button>
        </template>

        <template v-else-if="tool === 'hash'">
          <label class="tool-field"><span>{{ label('tools.workspace.algorithm', 'Algorithm') }}</span><Select v-model="algorithm" class="tool-select" :options="[{ value: 'SHA-1', label: 'SHA-1' }, { value: 'SHA-256', label: 'SHA-256' }, { value: 'SHA-384', label: 'SHA-384' }, { value: 'SHA-512', label: 'SHA-512' }]" /></label>
          <label class="tool-field tool-field--wide"><span>{{ label('tools.workspace.text', 'Text') }}</span><textarea v-model="input" rows="10" class="tool-input tool-input--mono" /></label>
        </template>

        <template v-else-if="tool === 'hmac'">
          <label class="tool-field"><span>{{ label('tools.workspace.algorithm', 'Algorithm') }}</span><Select v-model="algorithm" class="tool-select" :options="[{ value: 'SHA-256', label: 'SHA-256' }, { value: 'SHA-384', label: 'SHA-384' }, { value: 'SHA-512', label: 'SHA-512' }]" /></label>
          <label class="tool-field"><span>{{ label('tools.workspace.secretLabel', 'Secret') }}</span><span class="tool-input-wrap"><input v-model="secret" :type="showSecret ? 'text' : 'password'" autocomplete="off" class="tool-input tool-input--with-action" /><button type="button" class="tool-input-action" :aria-label="label(showSecret ? 'tools.workspace.hideValue' : 'tools.workspace.showValue', showSecret ? 'Hide value' : 'Show value')" :title="label(showSecret ? 'tools.workspace.hideValue' : 'tools.workspace.showValue', showSecret ? 'Hide value' : 'Show value')" @click="showSecret = !showSecret"><Icon :name="showSecret ? 'eyeOff' : 'eye'" size="sm" aria-hidden="true" /></button></span></label>
          <label class="tool-field tool-field--wide"><span>{{ label('tools.workspace.message', 'Message') }}</span><textarea v-model="input" rows="10" class="tool-input tool-input--mono" /></label>
        </template>

        <template v-else-if="tool === 'regex'">
          <label class="tool-field"><span>{{ label('tools.workspace.pattern', 'Pattern') }}</span><input v-model="pattern" type="text" class="tool-input tool-input--mono" /></label>
          <label class="tool-field"><span>{{ label('tools.workspace.flags', 'Flags') }}</span><input v-model="flags" type="text" inputmode="text" class="tool-input tool-input--mono" /></label>
          <label class="tool-field tool-field--wide"><span>{{ label('tools.workspace.testText', 'Test text') }}</span><textarea v-model="input" rows="6" class="tool-input tool-input--mono" /></label>
        </template>

        <template v-else-if="tool === 'http-status'">
          <label class="tool-field tool-field--wide"><span>{{ label('tools.workspace.statusSearch', 'Search code or name') }}</span><input v-model="input" type="search" class="tool-input" /></label>
        </template>

        <template v-else-if="tool === 'user-agent'">
          <label class="tool-field tool-field--wide"><span>{{ label('tools.workspace.userAgent', 'User-Agent') }}</span><textarea v-model="input" rows="6" class="tool-input tool-input--mono" /></label>
        </template>

        <template v-else-if="tool === 'ip-cidr'">
          <label class="tool-field tool-field--wide"><span>{{ label('tools.workspace.cidr', 'IPv4 / IPv6 CIDR') }}</span><input v-model="input" type="text" placeholder="192.168.1.0/24" class="tool-input tool-input--mono" /></label>
        </template>

        <template v-else-if="tool === 'api-builder'">
          <fieldset class="tool-form-section tool-form-section--request">
            <legend>{{ label('tools.workspace.requestSection', 'Request') }}</legend>
            <div class="tool-form-section__fields">
          <label class="tool-field"><span>{{ label('tools.workspace.method', 'Method') }}</span><Select v-model="api.method" class="tool-select" :options="methods.map(method => ({ value: method, label: method }))" /></label>
          <label class="tool-field"><span>{{ label('tools.workspace.url', 'URL') }}</span><input v-model="api.url" type="url" required placeholder="https://example.test/api" class="tool-input tool-input--mono" /></label>
          <label class="tool-field tool-field--wide"><span>{{ label('tools.workspace.query', 'Query parameters (JSON)') }}</span><textarea v-model="api.query" rows="3" class="tool-input tool-input--mono" placeholder="{ &quot;page&quot;: &quot;1&quot; }" /></label>
          <label class="tool-field tool-field--wide"><span>{{ label('tools.workspace.headers', 'Headers (JSON)') }}</span><textarea v-model="api.headers" rows="4" class="tool-input tool-input--mono" /></label>
            </div>
          </fieldset>
          <fieldset class="tool-form-section">
            <legend>{{ label('tools.workspace.authSection', 'Authentication') }}</legend>
            <div class="tool-form-section__fields">
          <label class="tool-field"><span>{{ label('tools.workspace.authorization', 'Authorization') }}</span><Select v-model="api.authType" class="tool-select" :options="[{ value: 'none', label: label('tools.workspace.authNone', 'None') }, { value: 'bearer', label: label('tools.workspace.authBearer', 'Bearer token') }, { value: 'basic', label: label('tools.workspace.authBasic', 'Basic authentication') }, { value: 'api-key', label: label('tools.workspace.authApiKey', 'API key') }]" /></label>
          <label v-if="api.authType !== 'none'" class="tool-field"><span>{{ label('tools.workspace.authValue', 'Authorization value') }}</span><span class="tool-input-wrap"><input v-model="api.authValue" :type="showAuthValue ? 'text' : 'password'" autocomplete="off" class="tool-input tool-input--mono tool-input--with-action" /><button type="button" class="tool-input-action" :aria-label="label(showAuthValue ? 'tools.workspace.hideValue' : 'tools.workspace.showValue', showAuthValue ? 'Hide value' : 'Show value')" :title="label(showAuthValue ? 'tools.workspace.hideValue' : 'tools.workspace.showValue', showAuthValue ? 'Hide value' : 'Show value')" @click="showAuthValue = !showAuthValue"><Icon :name="showAuthValue ? 'eyeOff' : 'eye'" size="sm" aria-hidden="true" /></button></span></label>
          <label v-if="api.authType === 'basic'" class="tool-field"><span>{{ label('tools.workspace.authUsername', 'Username') }}</span><input v-model="api.authUsername" type="text" autocomplete="off" class="tool-input" /></label>
          <label v-if="api.authType === 'api-key'" class="tool-field"><span>{{ label('tools.workspace.authHeader', 'API key header') }}</span><input v-model="api.authHeaderName" type="text" class="tool-input" /></label>
            </div>
          </fieldset>
          <fieldset class="tool-form-section">
            <legend>{{ label('tools.workspace.bodySection', 'Request body') }}</legend>
            <div class="tool-form-section__fields">
          <label class="tool-field"><span>{{ label('tools.workspace.bodyType', 'Body type') }}</span><Select v-model="api.bodyType" class="tool-select" :options="[{ value: 'json', label: label('tools.workspace.bodyJson', 'JSON') }, { value: 'form', label: label('tools.workspace.bodyForm', 'Form data') }, { value: 'text', label: label('tools.workspace.bodyText', 'Raw text') }]" /></label>
          <label class="tool-field tool-field--wide"><span>{{ label('tools.workspace.body', 'Body') }}</span><textarea v-model="api.body" rows="5" class="tool-input tool-input--mono" /></label>
            </div>
          </fieldset>
        </template>

        <template v-else-if="tool === 'curl-converter'">
          <label class="tool-field tool-field--wide"><span>{{ label('tools.workspace.curlCommand', 'cURL command') }}</span><textarea v-model="input" rows="9" class="tool-input tool-input--mono" /></label>
        </template>

        <template v-else-if="tool === 'json-to-struct'">
          <label class="tool-field"><span>{{ label('tools.workspace.rootName', 'Root name') }}</span><input v-model="rootName" type="text" class="tool-input" /></label>
          <label class="tool-field tool-field--wide"><span>{{ label('tools.workspace.json', 'JSON') }}</span><textarea v-model="input" rows="10" class="tool-input tool-input--mono" /></label>
          <label class="tool-field"><span>{{ label('tools.workspace.language', 'Language') }}</span><Select v-model="language" class="tool-select" :options="[{ value: 'typescript', label: label('tools.workspace.typescript', 'TypeScript') }, { value: 'go', label: label('tools.workspace.go', 'Go') }, { value: 'python', label: label('tools.workspace.python', 'Python') }]" /></label>
        </template>

        <template v-else-if="tool === 'cron'">
          <label class="tool-field"><span>{{ label('tools.workspace.cronExpression', '5-field expression') }}</span><input v-model="input" type="text" placeholder="*/15 * * * *" class="tool-input tool-input--mono" /></label>
          <label class="tool-field"><span>{{ label('tools.workspace.upcomingRuns', 'Upcoming runs') }}</span><input v-model.number="batch" type="number" min="1" max="20" class="tool-input" /></label>
        </template>

        <template v-else-if="tool === 'diff'">
          <label class="tool-field tool-field--wide"><span>{{ label('tools.workspace.original', 'Original') }}</span><textarea v-model="original" rows="7" class="tool-input tool-input--mono" /></label>
          <label class="tool-field tool-field--wide"><span>{{ label('tools.workspace.modified', 'Modified') }}</span><textarea v-model="modified" rows="7" class="tool-input tool-input--mono" /></label>
          <label class="tool-field"><span>{{ label('tools.workspace.diffMode', 'Diff mode') }}</span><Select v-model="diffMode" class="tool-select" :options="[{ value: 'lines', label: label('tools.workspace.lineDiff', 'Lines') }, { value: 'characters', label: label('tools.workspace.characterDiff', 'Characters') }]" /></label>
          <div class="tool-checks"><label><input v-model="ignoreCase" type="checkbox" /> {{ label('tools.workspace.ignoreCase', 'Ignore case') }}</label><label><input v-model="ignoreWhitespace" type="checkbox" /> {{ label('tools.workspace.ignoreWhitespace', 'Ignore whitespace') }}</label></div>
        </template>

        <template v-else-if="tool === 'markdown'">
          <label class="tool-field tool-field--wide"><span>{{ label('tools.workspace.markdown', 'Markdown') }}</span><textarea v-model="input" rows="12" class="tool-input tool-input--mono" /></label>
        </template>

        <template v-else-if="tool === 'qrcode'">
          <label class="tool-field tool-field--wide"><span>{{ label('tools.workspace.textOrUrl', 'Text or URL') }}</span><textarea v-model="input" rows="5" class="tool-input" /></label>
          <div class="tool-row"><label class="tool-field"><span>{{ label('tools.workspace.size', 'Size') }}</span><input v-model.number="qrSize" type="number" min="64" max="2048" class="tool-input" /></label><label class="tool-field"><span>{{ label('tools.workspace.errorCorrection', 'Error correction') }}</span><Select v-model="qrLevel" class="tool-select" :options="[{ value: 'L', label: 'L' }, { value: 'M', label: 'M' }, { value: 'Q', label: 'Q' }, { value: 'H', label: 'H' }]" /></label></div>
        </template>

        <label v-else-if="tool === 'jwt'" class="tool-field tool-field--wide"><span>{{ label('tools.workspace.jwt', 'JWT') }}</span><span class="tool-input-wrap"><input v-model="input" :type="showJwt ? 'text' : 'password'" autocomplete="off" spellcheck="false" class="tool-input tool-input--mono tool-input--with-action" /><button type="button" class="tool-input-action" :aria-label="label(showJwt ? 'tools.workspace.hideValue' : 'tools.workspace.showValue', showJwt ? 'Hide value' : 'Show value')" :title="label(showJwt ? 'tools.workspace.hideValue' : 'tools.workspace.showValue', showJwt ? 'Hide value' : 'Show value')" @click="showJwt = !showJwt"><Icon :name="showJwt ? 'eyeOff' : 'eye'" size="sm" aria-hidden="true" /></button></span></label>
        </div>
        <button type="submit" class="tool-button tool-button--primary" :disabled="isRunning"><span v-if="isRunning" class="tool-spinner" aria-hidden="true" /><Icon v-else name="play" size="sm" aria-hidden="true" />{{ isRunning ? label('tools.workspace.running', 'Processing...') : actionLabel }}</button>
      </form>

      <div class="tool-workspace__side">
      <section class="tool-panel tool-panel--output" :aria-label="label('tools.workspace.output', 'Output')" :aria-busy="isRunning">
        <div class="tool-panel__header">
          <div class="tool-panel__title">
            <span class="tool-panel__step">2</span>
            <div>
              <h2>{{ label('tools.workspace.output', 'Output') }}</h2>
              <p>{{ label('tools.workspace.outputHint', 'Results from the local operation appear here.') }}</p>
            </div>
          </div>
          <div class="tool-panel__actions">
            <button v-if="outputText || outputHtml || liveMarkdownHtml" type="button" class="tool-button tool-button--ghost" @click="copyOutput"><Icon name="copy" size="sm" aria-hidden="true" />{{ copied ? label('tools.workspace.copied', 'Copied') : label('tools.workspace.copy', 'Copy') }}</button>
            <button v-if="outputText || outputHtml || liveMarkdownHtml" type="button" class="tool-button tool-button--ghost" @click="downloadOutput"><Icon name="download" size="sm" aria-hidden="true" />{{ label('tools.workspace.download', 'Download') }}</button>
          </div>
        </div>
        <p v-if="error" class="tool-error" role="alert">{{ error }}</p>
        <p v-if="isRunning" class="tool-help" role="status" aria-live="polite">{{ label('tools.workspace.running', 'Processing...') }}</p>
        <div v-if="totpDetails" class="tool-totp-result">
          <strong class="tool-totp-result__code" aria-live="polite" aria-atomic="true">{{ totpDetails.code }}</strong>
          <span>{{ label('tools.workspace.remaining', 'Remaining') }}: {{ totpDetails.remainingSeconds }} {{ label('tools.workspace.seconds', 'seconds') }}</span>
          <progress class="tool-totp-result__progress" :value="totpDetails.remainingSeconds" :max="totpDetails.period" :aria-label="label('tools.workspace.remaining', 'Remaining')" />
          <span v-if="totpDetails.issuer">{{ label('tools.workspace.issuer', 'Issuer') }}: {{ totpDetails.issuer }}</span>
          <span v-if="totpDetails.account">{{ label('tools.workspace.account', 'Account') }}: {{ totpDetails.account }}</span>
          <span>{{ totpDetails.algorithm }} · {{ totpDetails.digits }} {{ label('tools.workspace.digits', 'digits') }} · {{ totpDetails.period }}{{ label('tools.workspace.period', 's period') }}</span>
        </div>
        <dl v-if="resultFields.length" class="tool-result-fields">
          <div v-for="field in resultFields" :key="field.key"><dt>{{ field.label }}</dt><dd>{{ field.value }}</dd></div>
        </dl>
        <div v-if="snippetResults.length" class="tool-snippets">
          <details v-for="(snippet, index) in snippetResults" :key="snippet.key" class="tool-disclosure" :open="index === 0">
            <summary>{{ snippet.label }}<Icon name="chevronDown" size="sm" aria-hidden="true" /></summary>
            <pre class="tool-output" tabindex="0">{{ snippet.code }}</pre>
          </details>
        </div>
        <details v-if="resultFields.length || snippetResults.length" class="tool-disclosure tool-raw-output">
          <summary>{{ label('tools.workspace.rawOutput', 'Full JSON output') }}<Icon name="chevronDown" size="sm" aria-hidden="true" /></summary>
          <pre class="tool-output" tabindex="0">{{ outputText }}</pre>
        </details>
        <pre v-else-if="outputText && !totpDetails" class="tool-output tool-output--mono" tabindex="0">{{ outputText }}</pre>
        <div v-if="outputHtml || liveMarkdownHtml" class="tool-markdown" tabindex="0" :aria-label="label('tools.workspace.output', 'Output')" v-html="liveMarkdownHtml || outputHtml" />
        <img v-if="qrDataUrl" :src="qrDataUrl" :alt="label('tools.workspace.generatedQr', 'Generated QR code')" class="tool-qr" />
        <div v-if="qrDataUrl" class="tool-panel__actions tool-panel__actions--qr">
          <button type="button" class="tool-button tool-button--ghost" @click="downloadQr('png')"><Icon name="download" size="sm" aria-hidden="true" />{{ label('tools.workspace.downloadPng', 'Download PNG') }}</button>
          <button type="button" class="tool-button tool-button--ghost" @click="downloadQr('svg')"><Icon name="download" size="sm" aria-hidden="true" />{{ label('tools.workspace.downloadSvg', 'Download SVG') }}</button>
        </div>
        <ul v-if="statusResults.length" class="tool-results" tabindex="0" :aria-label="label('tools.workspace.output', 'Output')"><li v-for="status in statusResults" :key="status.code"><strong>{{ status.code }} {{ status.name }}</strong><span>{{ status.meaning }}</span><p>{{ status.commonUse }}</p></li></ul>
        <ul v-if="diffResults.length" class="tool-results tool-results--diff" tabindex="0" :aria-label="label('tools.workspace.output', 'Output')"><li v-for="(line, index) in diffResults" :key="`${line.type}-${index}`" :class="`is-${line.type}`"><span>{{ line.type === 'added' ? '+' : line.type === 'removed' ? '-' : ' ' }}</span>{{ line.value }}</li></ul>
        <ul v-if="characterDiffResults.length" class="tool-results tool-results--diff" tabindex="0" :aria-label="label('tools.workspace.output', 'Output')"><li v-for="(part, index) in characterDiffResults" :key="`${part.type}-${index}`" :class="`is-${part.type}`"><span>{{ part.type === 'added' ? '+' : part.type === 'removed' ? '-' : ' ' }}</span>{{ part.value }}</li></ul>
        <div v-if="!isRunning && !outputText && !outputHtml && !liveMarkdownHtml && !qrDataUrl && !statusResults.length && !diffResults.length && !characterDiffResults.length && !error" class="tool-empty">
          <span class="tool-empty__icon" aria-hidden="true"><Icon :name="definition.icon" size="lg" /></span>
          <strong>{{ label('tools.workspace.emptyTitle', 'No result yet') }}</strong>
          <span>{{ label('tools.workspace.emptyDescription', 'Complete the input and run the tool to see the result here.') }}</span>
        </div>
      </section>
      </div>
    </div>

      <details class="tool-panel tool-guide">
        <summary class="tool-guide__header">
          <span class="tool-guide__icon" aria-hidden="true"><Icon name="lightbulb" size="md" /></span>
          <div>
            <strong id="tool-guide-title">{{ label('tools.workspace.guideTitle', 'How to use') }}</strong>
            <p>{{ label('tools.workspace.guideSubtitle', 'A short, repeatable workflow for this utility.') }}</p>
          </div>
          <Icon name="chevronDown" size="sm" class="tool-guide__chevron" aria-hidden="true" />
        </summary>
        <div class="tool-guide__content">
        <ol class="tool-guide__steps">
          <li>
            <span>1</span>
            <div><strong>{{ label('tools.workspace.guideInputTitle', 'Enter parameters') }}</strong><p>{{ label('tools.workspace.guideInputDescription', 'Provide the values required by the tool on the left.') }}</p></div>
          </li>
          <li>
            <span>2</span>
            <div><strong>{{ label('tools.workspace.guideRunTitle', 'Run locally') }}</strong><p>{{ label('tools.workspace.guideRunDescription', 'Start the operation without sending the input to ModuRelay.') }}</p></div>
          </li>
          <li>
            <span>3</span>
            <div><strong>{{ label('tools.workspace.guideOutputTitle', 'Use the result') }}</strong><p>{{ label('tools.workspace.guideOutputDescription', 'Review, copy, or download the generated result when available.') }}</p></div>
          </li>
        </ol>
        <div class="tool-workspace__context-copy">
          <strong>{{ label('tools.workspace.contextTitle', 'Local tool workspace') }}</strong>
          <p>{{ label('tools.categoryDescription.' + definition.category, categoryLabel) }}</p>
          <ul>
            <li><Icon name="checkCircle" size="sm" aria-hidden="true" />{{ label('tools.workspace.contextPointLocal', 'Runs in this browser') }}</li>
            <li><Icon name="checkCircle" size="sm" aria-hidden="true" />{{ label('tools.workspace.contextPointPrivate', 'Inputs are not uploaded') }}</li>
            <li><Icon name="checkCircle" size="sm" aria-hidden="true" />{{ label('tools.workspace.contextPointReusable', 'Reusable engineering utility') }}</li>
          </ul>
        </div>
        <p class="tool-guide__privacy"><Icon name="lock" size="sm" aria-hidden="true" />{{ label('tools.workspace.privacyBanner', 'Tool inputs are processed locally in your browser.') }}</p>
        </div>
      </details>
  </section>
</template>

<script setup lang="ts">
import Select from '@/components/common/Select.vue'
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import Icon from '@/components/icons/Icon.vue'
import { getDefaultToolOperation } from './defaults'
import { getToolDefinition, type ToolId } from './registry'
import {
  calculateCidr, currentTimestamp, curlToSnippets, dateToTimestamp, decodeBase64Utf8, decodeJwt, decodeUrlComponent, diffCharacters, diffLines, encodeBase64Utf8, encodeUrlComponent, estimateEntropyBits, executeRegexInWorker, formatJson, generateApiSnippets, generatePassword, generateRandomString, generateTotp, generateUuidV4, generateUuidV7, getRandomAlphabetSize, hashText, hmacText, jsonToCsv, jsonToGo, jsonToPython, jsonToTypeScript, markdownToSafeHtml, minifyJson, nextCronRuns, parseCron, parseOtpAuthUri, parseUserAgent, queryJsonPath, searchHttpStatuses, timestampToDate, validateApiRequestUrl, validateJson, validateQrInput, type ApiRequestSpec, type CharacterDiff, type DiffLine, type HashAlgorithm, type RandomStringOptions,
} from './core'

const props = defineProps<{ tool: ToolId }>()
const { t } = useI18n()
const appStore = useAppStore()
const definition = computed(() => getToolDefinition(props.tool) || { id: props.tool, route: `/tools/${props.tool}`, titleKey: props.tool, descriptionKey: '', icon: 'cube' as const, category: 'developer' as const, enabled: true as const })
const noticeKey = computed(() => {
  if (props.tool === 'jwt') return 'tools.notices.jwt'
  if (props.tool === 'api-builder') return 'tools.notices.request'
  if (props.tool === 'curl-converter') return 'tools.notices.curl'
  if (props.tool === 'regex') return 'tools.notices.regex'
  return ''
})
const categoryLabel = computed(() => label('tools.categories.' + definition.value.category, definition.value.category))
const actionLabel = computed(() => label('tools.workspace.actions.' + props.tool, label('tools.workspace.run', 'Run locally')))
const input = ref('')
const secret = ref('')
const showSecret = ref(false)
const showAuthValue = ref(false)
const showJwt = ref(false)
const pattern = ref('')
const flags = ref('g')
const operation = ref(getDefaultToolOperation(props.tool))
const jsonPathExpression = ref('')
const timestampUnit = ref<'auto' | 'seconds' | 'milliseconds'>('auto')
const algorithm = ref<HashAlgorithm>('SHA-256')
const outputText = ref('')
const outputHtml = ref('')
const liveMarkdownHtml = ref('')
const qrDataUrl = ref('')
const qrSvg = ref('')
const error = ref('')
const copied = ref(false)
const isRunning = ref(false)
const batch = ref(1)
const indent = ref(2)
const urlSafe = ref(false)
const uuidVariant = ref<'v4' | 'v7'>('v4')
const rootName = ref('Root')
const language = ref<'typescript' | 'go' | 'python'>('typescript')
const original = ref('')
const modified = ref('')
const diffMode = ref<'lines' | 'characters'>('lines')
const ignoreCase = ref(false)
const ignoreWhitespace = ref(false)
const qrSize = ref(256)
const qrLevel = ref<'L' | 'M' | 'Q' | 'H'>('M')
const totpDetails = ref<{ code: string; remainingSeconds: number; issuer?: string; account?: string; period: number; digits: number; algorithm: string } | null>(null)
let totpInterval: number | undefined
let markdownPreviewTimer: number | undefined
let copiedFeedbackTimer: number | undefined
const statusResults = ref<ReturnType<typeof searchHttpStatuses>>([])
const diffResults = ref<DiffLine[]>([])
const characterDiffResults = ref<CharacterDiff[]>([])

// Presentation only: copying and downloading always use the complete original output.
const parsedResult = computed<Record<string, unknown> | null>(() => {
  if (!['hash', 'hmac', 'timestamp', 'user-agent', 'ip-cidr', 'api-builder', 'curl-converter'].includes(props.tool) || !outputText.value) return null
  try {
    const value: unknown = JSON.parse(outputText.value)
    return value !== null && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, unknown> : null
  } catch {
    return null
  }
})
const resultFields = computed(() => {
  if (!parsedResult.value || props.tool === 'api-builder' || props.tool === 'curl-converter') return []
  const keys: Record<string, string> = {
    algorithm: 'tools.workspace.algorithm', hex: 'tools.workspace.hex', base64: 'tools.workspace.base64Encoding',
    milliseconds: 'tools.workspace.milliseconds', seconds: 'tools.workspace.seconds',
    date: 'tools.workspace.dateTime', local: 'tools.workspace.localTime', utc: 'tools.workspace.utcTime', iso: 'tools.workspace.isoTime',
    browser: 'tools.values.browser', browserVersion: 'tools.values.browserVersion', os: 'tools.values.os',
    osVersion: 'tools.values.osVersion', device: 'tools.values.device', engine: 'tools.values.engine', architecture: 'tools.values.architecture',
    version: 'tools.workspace.ipVersion', input: 'tools.workspace.input', networkAddress: 'tools.values.network',
    broadcastAddress: 'tools.values.broadcast', subnetMask: 'tools.values.mask', wildcardMask: 'tools.values.wildcard',
    prefix: 'tools.workspace.prefix', firstHost: 'tools.values.firstHost', lastHost: 'tools.values.lastHost',
    totalAddresses: 'tools.values.total', usableHosts: 'tools.values.usable', addressRange: 'tools.workspace.addressRange',
  }
  return Object.entries(parsedResult.value).map(([key, value]) => ({
    key, label: label(keys[key] || key, key),
    value: Array.isArray(value) ? value.join(' → ') : value === null ? '—' : typeof value === 'object' ? JSON.stringify(value) : String(value),
  }))
})
const snippetResults = computed(() => {
  if (!parsedResult.value || !['api-builder', 'curl-converter'].includes(props.tool)) return []
  return Object.entries(parsedResult.value).filter((entry): entry is [string, string] => typeof entry[1] === 'string').map(([key, code]) => ({
    key, code, label: ({ curl: 'cURL', fetch: 'JavaScript · Fetch', python: 'Python', go: 'Go' } as Record<string, string>)[key] || key,
  }))
})
// Reset, route changes and new runs invalidate results from older asynchronous work.
let operationGeneration = 0

const randomAlphabetSize = computed(() => getRandomAlphabetSize(options))
const randomEntropyBits = computed(() => estimateEntropyBits(options.length, randomAlphabetSize.value))
const randomStrength = computed(() => {
  if (randomEntropyBits.value >= 128) return label('tools.workspace.strengthVeryStrong', 'Very strong')
  if (randomEntropyBits.value >= 80) return label('tools.workspace.strengthStrong', 'Strong')
  if (randomEntropyBits.value >= 50) return label('tools.workspace.strengthModerate', 'Moderate')
  return label('tools.workspace.strengthWeak', 'Weak')
})
const options = reactive({ length: 24, uppercase: true, lowercase: true, numbers: true, symbols: true, customCharacters: '', excludeCharacters: '' }) satisfies RandomStringOptions
type ApiAuthType = NonNullable<ApiRequestSpec['authorization']>['type']
type ApiBuilderState = {
  url: string
  method: ApiRequestSpec['method']
  query: string
  headers: string
  body: string
  bodyType: NonNullable<ApiRequestSpec['bodyType']>
  authType: 'none' | ApiAuthType
  authValue: string
  authUsername: string
  authHeaderName: string
}
const api = reactive<ApiBuilderState>({ url: '', method: 'GET', query: '{}', headers: '{}', body: '', bodyType: 'json', authType: 'none', authValue: '', authUsername: '', authHeaderName: 'X-API-Key' })
const methods: readonly ApiRequestSpec['method'][] = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD', 'OPTIONS']

function label(key: string, fallback: string): string {
  const translated = t(key)
  return translated === key ? fallback : translated
}

function resetOutput(): void {
  if (copiedFeedbackTimer !== undefined) {
    window.clearTimeout(copiedFeedbackTimer)
    copiedFeedbackTimer = undefined
  }
  outputText.value = ''
  outputHtml.value = ''
  liveMarkdownHtml.value = ''
  qrDataUrl.value = ''
  qrSvg.value = ''
  error.value = ''
  copied.value = false
  statusResults.value = []
  diffResults.value = []
  characterDiffResults.value = []
  totpDetails.value = null
}

function stopTotpRefresh(): void {
  if (totpInterval !== undefined) {
    window.clearInterval(totpInterval)
    totpInterval = undefined
  }
}

async function refreshTotp(config: Parameters<typeof generateTotp>[0], generation: number): Promise<void> {
  const result = await generateTotp(config)
  if (generation !== operationGeneration) return
  totpDetails.value = { ...result, issuer: config.issuer, account: config.account }
  outputText.value = result.code
}

function startTotpRefresh(config: Parameters<typeof generateTotp>[0], generation: number): void {
  if (generation !== operationGeneration) return
  stopTotpRefresh()
  totpInterval = window.setInterval(() => {
    if (generation !== operationGeneration) return
    void refreshTotp(config, generation).catch((cause) => {
      if (generation !== operationGeneration) return
      error.value = cause instanceof Error ? cause.message : label('tools.workspace.failed', 'Unable to process this input')
      stopTotpRefresh()
    })
  }, 1000)
}

function resetTool(): void {
  operationGeneration += 1
  isRunning.value = false
  stopTotpRefresh()
  if (markdownPreviewTimer !== undefined) {
    window.clearTimeout(markdownPreviewTimer)
    markdownPreviewTimer = undefined
  }
  input.value = ''
  secret.value = ''
  showSecret.value = false
  showAuthValue.value = false
  showJwt.value = false
  pattern.value = ''
  flags.value = 'g'
  operation.value = getDefaultToolOperation(props.tool)
  jsonPathExpression.value = ''
  timestampUnit.value = 'auto'
  algorithm.value = 'SHA-256'
  batch.value = 1
  indent.value = 2
  urlSafe.value = false
  uuidVariant.value = 'v4'
  rootName.value = 'Root'
  language.value = 'typescript'
  original.value = ''
  modified.value = ''
  diffMode.value = 'lines'
  ignoreCase.value = false
  ignoreWhitespace.value = false
  qrSize.value = 256
  qrLevel.value = 'M'
  options.length = 24
  options.uppercase = true
  options.lowercase = true
  options.numbers = true
  options.symbols = true
  options.customCharacters = ''
  options.excludeCharacters = ''
  api.url = ''
  api.method = 'GET'
  api.query = '{}'
  api.headers = '{}'
  api.body = ''
  api.bodyType = 'json'
  api.authType = 'none'
  api.authValue = ''
  api.authUsername = ''
  api.authHeaderName = 'X-API-Key'
  resetOutput()
}

function scheduleMarkdownPreview(): void {
  if (markdownPreviewTimer !== undefined) window.clearTimeout(markdownPreviewTimer)
  if (props.tool !== 'markdown' || !input.value.trim()) {
    liveMarkdownHtml.value = ''
    if (props.tool === 'markdown') outputHtml.value = ''
    return
  }
  outputHtml.value = ''
  markdownPreviewTimer = window.setTimeout(() => {
    try {
      liveMarkdownHtml.value = markdownToSafeHtml(input.value)
    } catch {
      liveMarkdownHtml.value = ''
    }
    markdownPreviewTimer = undefined
  }, 120)
}

function showCurrentTimestamp(): void {
  resetOutput()
  const result = currentTimestamp()
  input.value = String(result.milliseconds)
  timestampUnit.value = 'milliseconds'
  outputText.value = JSON.stringify(result, null, 2)
}

function jsonStringMap(value: string, field: string): Record<string, string> {
  if (!value.trim()) return {}
  const parsed: unknown = JSON.parse(value)
  if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) throw new Error(`${field} must be a JSON object`)
  return Object.fromEntries(Object.entries(parsed).map(([key, item]) => [key, String(item)]))
}

function requireInteger(value: number, min: number, max: number): number {
  if (!Number.isInteger(value) || value < min || value > max) {
    throw new Error(`${label('tools.workspace.invalidNumber', 'Enter a whole number in range')} (${min}-${max})`)
  }
  return value
}

function validateApiBuilderUrl(value: string): string {
  try {
    return validateApiRequestUrl(value)
  } catch (cause) {
    const message = cause instanceof Error ? cause.message : ''
    if (message === 'API URL is required') {
      throw new Error(label('tools.workspace.apiUrlRequired', 'API URL is required'))
    }
    throw new Error(label('tools.workspace.apiUrlInvalid', 'Enter an absolute HTTP(S) URL'))
  }
}

function requestAuthorization(): ApiRequestSpec['authorization'] {
  if (api.authType === 'none') return undefined
  if (!api.authValue.trim()) throw new Error(label('tools.workspace.authValueRequired', 'Authorization value is required'))
  if (api.authType === 'basic' && !api.authUsername.trim()) throw new Error(label('tools.workspace.authUsernameRequired', 'Basic authentication username is required'))
  if (api.authType === 'api-key' && !api.authHeaderName.trim()) throw new Error(label('tools.workspace.authHeaderRequired', 'API key header name is required'))
  if (api.authType === 'basic') return { type: 'basic', value: api.authValue, username: api.authUsername }
  if (api.authType === 'api-key') return { type: 'api-key', value: api.authValue, headerName: api.authHeaderName }
  return { type: 'bearer', value: api.authValue }
}

async function runTool(): Promise<void> {
  if (isRunning.value) return
  const generation = ++operationGeneration
  stopTotpRefresh()
  resetOutput()
  isRunning.value = true
  try {
    switch (props.tool) {
      case 'totp': {
        const config = input.value.toLowerCase().startsWith('otpauth://') ? parseOtpAuthUri(input.value) : { secret: input.value, algorithm: 'SHA-1' as const, digits: 6 as const, period: 30 }
        const parsedConfig = input.value.toLowerCase().startsWith('otpauth://') ? config : { ...config, issuer: undefined, account: undefined }
        await refreshTotp(parsedConfig, generation)
        startTotpRefresh(parsedConfig, generation)
        break
      }
      case 'password':
        requireInteger(options.length, 1, 8192)
        requireInteger(batch.value, 1, 20)
        if (options.length * batch.value > 200_000) throw new Error(label('tools.workspace.outputTooLarge', 'Reduce length or batch size before generating the result'))
        outputText.value = Array.from({ length: batch.value }, () => generatePassword(options)).join('\n')
        break
      case 'random-string':
        requireInteger(options.length, 1, 8192)
        requireInteger(batch.value, 1, 20)
        if (options.length * batch.value > 200_000) throw new Error(label('tools.workspace.outputTooLarge', 'Reduce length or batch size before generating the result'))
        outputText.value = Array.from({ length: batch.value }, () => generateRandomString(options)).join('\n')
        break
      case 'uuid':
        requireInteger(batch.value, 1, 100)
        outputText.value = Array.from({ length: batch.value }, () => uuidVariant.value === 'v7' ? generateUuidV7() : generateUuidV4()).join('\n')
        break
      case 'json':
        if (operation.value === 'format') requireInteger(indent.value, 0, 10)
        outputText.value = operation.value === 'format' ? formatJson(input.value, indent.value) : operation.value === 'minify' ? minifyJson(input.value) : JSON.stringify(validateJson(input.value), null, 2)
        break
      case 'json-path':
        outputText.value = JSON.stringify(queryJsonPath(input.value, jsonPathExpression.value), null, 2)
        break
      case 'json-to-csv':
        outputText.value = jsonToCsv(input.value)
        break
      case 'base64':
        outputText.value = operation.value === 'encode' ? encodeBase64Utf8(input.value, urlSafe.value) : decodeBase64Utf8(input.value, urlSafe.value)
        break
      case 'url':
        outputText.value = operation.value === 'encode' ? encodeUrlComponent(input.value) : decodeUrlComponent(input.value)
        break
      case 'timestamp':
        outputText.value = operation.value === 'timestampToDate' ? JSON.stringify(timestampToDate(input.value, timestampUnit.value), null, 2) : JSON.stringify(dateToTimestamp(input.value), null, 2)
        break
      case 'jwt':
        outputText.value = JSON.stringify(decodeJwt(input.value), null, 2)
        break
      case 'hash': {
        const result = await hashText(input.value, algorithm.value)
        if (generation !== operationGeneration) return
        outputText.value = JSON.stringify(result, null, 2)
        break
      }
      case 'hmac': {
        const result = await hmacText(input.value, secret.value, algorithm.value as Exclude<HashAlgorithm, 'SHA-1'>)
        if (generation !== operationGeneration) return
        outputText.value = JSON.stringify(result, null, 2)
        break
      }
      case 'regex': {
        const result = await executeRegexInWorker(pattern.value, flags.value, input.value)
        if (generation !== operationGeneration) return
        outputText.value = JSON.stringify(result, null, 2)
        break
      }
      case 'http-status':
        statusResults.value = searchHttpStatuses(input.value)
        break
      case 'user-agent':
        outputText.value = JSON.stringify(parseUserAgent(input.value), null, 2)
        break
      case 'ip-cidr':
        outputText.value = JSON.stringify(calculateCidr(input.value), null, 2)
        break
      case 'api-builder':
        outputText.value = JSON.stringify(generateApiSnippets({ method: api.method, url: validateApiBuilderUrl(api.url), query: jsonStringMap(api.query, label('tools.workspace.query', 'Query parameters')), headers: jsonStringMap(api.headers, label('tools.workspace.headers', 'Headers')), body: api.body || undefined, bodyType: api.body ? api.bodyType : undefined, authorization: requestAuthorization() }), null, 2)
        break
      case 'curl-converter':
        outputText.value = JSON.stringify(curlToSnippets(input.value), null, 2)
        break
      case 'json-to-struct':
        outputText.value = language.value === 'typescript' ? jsonToTypeScript(input.value, { rootName: rootName.value }) : language.value === 'go' ? jsonToGo(input.value, { rootName: rootName.value }) : jsonToPython(input.value, { rootName: rootName.value })
        break
      case 'cron':
        requireInteger(batch.value, 1, 20)
        outputText.value = JSON.stringify({ ...parseCron(input.value), timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone || 'local', nextRuns: nextCronRuns(input.value, batch.value).map((date) => date.toISOString()) }, null, 2)
        break
      case 'diff':
        if (diffMode.value === 'characters') {
          characterDiffResults.value = diffCharacters(original.value, modified.value)
        } else {
          diffResults.value = diffLines(original.value, modified.value, { ignoreCase: ignoreCase.value, ignoreWhitespace: ignoreWhitespace.value })
        }
        break
      case 'markdown':
        outputHtml.value = markdownToSafeHtml(input.value)
        break
      case 'qrcode': {
        const qr = validateQrInput(input.value, { size: qrSize.value, errorCorrection: qrLevel.value })
        const module = await import('qrcode')
        if (generation !== operationGeneration) return
        const dataUrl = await module.toDataURL(qr.value, { width: qr.size, errorCorrectionLevel: qr.errorCorrection })
        if (generation !== operationGeneration) return
        const svg = await module.toString(qr.value, { type: 'svg', width: qr.size, errorCorrectionLevel: qr.errorCorrection })
        if (generation !== operationGeneration) return
        qrDataUrl.value = dataUrl
        qrSvg.value = svg
        break
      }
    }
  } catch (cause) {
    if (generation !== operationGeneration) return
    error.value = cause instanceof Error ? cause.message : label('tools.workspace.failed', 'Unable to process this input')
  } finally {
    if (generation === operationGeneration) isRunning.value = false
  }
}

async function copyOutput(): Promise<void> {
  const value = outputText.value || liveMarkdownHtml.value || outputHtml.value
  if (!value) return
  const generation = operationGeneration
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(value)
    } else {
      const textarea = document.createElement('textarea')
      try {
        textarea.value = value
        textarea.setAttribute('readonly', '')
        textarea.style.position = 'fixed'
        textarea.style.opacity = '0'
        document.body.appendChild(textarea)
        textarea.select()
        if (!document.execCommand('copy')) throw new Error('Clipboard is unavailable')
      } finally {
        textarea.remove()
      }
    }
    if (generation !== operationGeneration) return
    copied.value = true
    appStore.showSuccess(label('tools.workspace.copied', 'Copied'))
    if (copiedFeedbackTimer !== undefined) window.clearTimeout(copiedFeedbackTimer)
    copiedFeedbackTimer = window.setTimeout(() => {
      if (generation === operationGeneration) copied.value = false
      copiedFeedbackTimer = undefined
    }, 1500)
  } catch {
    if (generation !== operationGeneration) return
    error.value = label('tools.workspace.copyFailed', 'Copy failed; copy the output manually')
  }
}

function triggerDownload(content: string, filename: string, type: string): void {
  const url = URL.createObjectURL(new Blob([content], { type }))
  const anchor = document.createElement('a')
  anchor.href = url
  anchor.download = filename
  anchor.click()
  window.setTimeout(() => URL.revokeObjectURL(url), 0)
}

function downloadOutput(): void {
  const value = outputText.value || liveMarkdownHtml.value || outputHtml.value
  if (!value) return
  const isHtml = props.tool === 'markdown' && Boolean(liveMarkdownHtml.value || outputHtml.value)
  const extension = isHtml ? 'html' : ['json', 'json-path'].includes(props.tool) ? 'json' : props.tool === 'json-to-csv' ? 'csv' : 'txt'
  const mimeType = isHtml ? 'text/html;charset=utf-8' : props.tool === 'json-to-csv' ? 'text/csv;charset=utf-8' : 'text/plain;charset=utf-8'
  triggerDownload(value, `${props.tool}-output.${extension}`, mimeType)
}

function downloadQr(format: 'png' | 'svg'): void {
  if (format === 'png' && qrDataUrl.value) {
    const anchor = document.createElement('a')
    anchor.href = qrDataUrl.value
    anchor.download = `${props.tool}.png`
    anchor.click()
  } else if (format === 'svg' && qrSvg.value) {
    triggerDownload(qrSvg.value, `${props.tool}.svg`, 'image/svg+xml;charset=utf-8')
  }
}

watch(() => props.tool, () => { resetTool(); scheduleMarkdownPreview() })
watch(input, scheduleMarkdownPreview)
onBeforeUnmount(() => {
  operationGeneration += 1
  stopTotpRefresh()
  if (markdownPreviewTimer !== undefined) window.clearTimeout(markdownPreviewTimer)
  if (copiedFeedbackTimer !== undefined) window.clearTimeout(copiedFeedbackTimer)
})
</script>

<style scoped>
.tool-workspace {
  width: 100%;
  min-width: 0;
  color: var(--color-text-primary);
  font-size: 14px;
}
.tool-workspace__header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px 16px;
  margin-bottom: 20px;
}
.tool-workspace__icon {
  display: grid;
  width: 48px;
  height: 48px;
  flex: 0 0 48px;
  place-items: center;
  border-radius: 14px;
  background: var(--color-primary-soft);
  color: var(--color-primary);
}
.tool-workspace__heading { flex: 1 1 280px; min-width: 0; }
.tool-workspace__eyebrow {
  display: block;
  margin-bottom: 4px;
  color: var(--color-text-muted);
  font-size: 12px;
  font-weight: 500;
}
.tool-workspace h1 { margin: 0; font-size: 24px; font-weight: 650; line-height: 1.35; }
.tool-workspace__heading > p {
  margin: 6px 0 0;
  color: var(--color-text-secondary);
  line-height: 1.6;
  overflow-wrap: anywhere;
}
.tool-workspace__badges { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.tool-workspace__badges > span {
  display: inline-flex;
  min-height: 28px;
  align-items: center;
  gap: 5px;
  padding: 3px 8px;
  border-radius: 7px;
  background: var(--color-surface-soft);
  color: var(--color-text-secondary);
  font-size: 12px;
  white-space: nowrap;
}
.tool-workspace__badges svg { color: var(--color-primary); }
.tool-workspace__notice {
  margin: 0 0 16px;
  padding: 10px 12px;
  border-left: 3px solid var(--color-info);
  border-radius: 0 8px 8px 0;
  background: var(--color-info-soft);
  color: var(--color-text-secondary);
  font-size: 13px;
  line-height: 1.6;
}
.tool-workspace__grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  align-items: start;
  gap: 16px;
}
.tool-workspace__side { min-width: 0; }
.tool-panel {
  min-width: 0;
  padding: 20px;
  border: 1px solid var(--color-border);
  border-radius: 14px;
  background: var(--color-surface);
  box-shadow: var(--shadow-xs);
}
.tool-panel__header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 20px;
}
.tool-panel__title { display: flex; min-width: 0; align-items: center; gap: 10px; }
.tool-panel__title > div { min-width: 0; }
.tool-panel__step {
  display: grid;
  width: 28px;
  height: 28px;
  flex: 0 0 28px;
  place-items: center;
  border-radius: 8px;
  background: var(--color-primary-soft);
  color: var(--color-primary);
  font-size: 13px;
  font-weight: 650;
}
.tool-panel h2 { margin: 0; font-size: 16px; font-weight: 650; }
.tool-panel__title p { margin: 3px 0 0; color: var(--color-text-muted); font-size: 12px; line-height: 1.5; }
.tool-panel__actions { display: flex; flex-wrap: wrap; gap: 8px; }
.tool-panel__actions--qr { justify-content: center; margin-top: 16px; }
.tool-form-fields, .tool-form-section__fields, .tool-row {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  align-items: start;
  gap: 16px;
  min-width: 0;
}
.tool-field { display: grid; min-width: 0; gap: 8px; color: var(--color-text-secondary); font-weight: 500; }
.tool-field--wide, .tool-help, .tool-checks, .tool-check, .tool-row, .tool-form-section { grid-column: 1 / -1; }
.tool-form-section { margin: 0; padding: 0; border: 0; }
.tool-form-section + .tool-form-section { padding-top: 16px; border-top: 1px solid var(--color-border-subtle); }
.tool-form-section legend { width: 100%; margin-bottom: 12px; padding: 0; color: var(--color-text-primary); font-size: 14px; font-weight: 650; }
.tool-form-section--request .tool-form-section__fields { grid-template-columns: minmax(100px, .32fr) minmax(0, 1fr); }
.tool-input {
  width: 100%;
  min-width: 0;
  min-height: 40px;
  box-sizing: border-box;
  padding: 8px 11px;
  border: 1px solid var(--color-border-strong);
  border-radius: 9px;
  background: var(--color-surface-soft);
  color: var(--color-text-primary);
  font: inherit;
  font-weight: 400;
  transition: border-color 160ms ease, background-color 160ms ease;
}
textarea.tool-input { min-height: 120px; line-height: 1.65; resize: vertical; }
.tool-form-section textarea.tool-input { min-height: 80px; }
.tool-select :deep(.select-trigger) { height: 40px; min-height: 40px; padding: 8px 11px; border-radius: 9px; background: var(--color-surface-soft); }
.tool-select :deep(.select-trigger:hover) { background: var(--color-surface-raised); }
.tool-input:hover:not(:focus) { border-color: var(--color-primary-border); }
.tool-input:focus { border-color: var(--color-primary); background: var(--color-surface-raised); }
.tool-input:focus-visible, .tool-input-action:focus-visible, .tool-button:focus-visible,
.tool-guide__header:focus-visible, .tool-disclosure > summary:focus-visible, .tool-output:focus-visible,
.tool-markdown:focus-visible, .tool-results:focus-visible {
  outline: 2px solid var(--color-primary);
  outline-offset: 3px;
}
.tool-input-wrap { position: relative; display: block; min-width: 0; }
.tool-input--with-action { padding-right: 44px; }
.tool-input-action {
  position: absolute;
  top: 50%;
  right: 2px;
  display: grid;
  width: 34px;
  height: 34px;
  place-items: center;
  border: 0;
  border-radius: 7px;
  background: transparent;
  color: var(--color-text-secondary);
  cursor: pointer;
  transform: translateY(-50%);
}
.tool-input-action:hover { background: var(--color-primary-soft); color: var(--color-primary); }
.tool-input--mono, .tool-output, .tool-result-fields dd, .tool-totp-result__code {
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
}
.tool-checks { display: flex; flex-wrap: wrap; gap: 8px 20px; }
.tool-check, .tool-checks label { display: inline-flex; min-height: 36px; align-items: center; gap: 8px; color: var(--color-text-secondary); }
.tool-check input, .tool-checks input { width: 16px; height: 16px; flex: 0 0 16px; margin: 0; accent-color: var(--color-primary); }
.tool-help { margin: 0; color: var(--color-text-muted); font-size: 13px; line-height: 1.6; }
.tool-form-fields > .tool-button { grid-column: 1 / -1; justify-self: start; }
.tool-button {
  display: inline-flex;
  min-width: 0;
  min-height: 36px;
  align-items: center;
  justify-content: center;
  gap: 7px;
  padding: 7px 12px;
  border: 1px solid transparent;
  border-radius: 9px;
  cursor: pointer;
  font: inherit;
  font-size: 13px;
  font-weight: 550;
  line-height: 1.5;
  transition: background-color 160ms ease, border-color 160ms ease, color 160ms ease;
}
.tool-button--primary {
  width: 100%;
  min-height: 40px;
  margin-top: 20px;
  background: var(--color-action);
  color: var(--color-on-action);
}
.tool-button--primary:hover:not(:disabled) { background: var(--color-action-hover); }
.tool-button--primary:active:not(:disabled) { background: var(--color-action-active); }
.tool-button--primary:disabled { opacity: .65; cursor: wait; }
.tool-button--ghost { border-color: var(--color-border); background: transparent; color: var(--color-text-secondary); }
.tool-button--ghost:hover { border-color: var(--color-primary-border); background: var(--color-primary-soft); color: var(--color-primary); }
.tool-spinner { width: 14px; height: 14px; border: 2px solid currentColor; border-right-color: transparent; border-radius: 50%; animation: tool-spin .7s linear infinite; }
.tool-output {
  max-height: 560px;
  margin: 0;
  padding: 16px;
  overflow: auto;
  border-radius: 9px;
  background: var(--color-surface-soft);
  color: var(--color-text-primary);
  font-size: 13px;
  line-height: 1.75;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  tab-size: 2;
}
.tool-result-fields { display: grid; margin: 0; }
.tool-result-fields > div { display: grid; grid-template-columns: minmax(90px, .36fr) minmax(0, 1fr); gap: 16px; padding: 12px 0; }
.tool-result-fields > div + div { border-top: 1px solid var(--color-border-subtle); }
.tool-result-fields dt { color: var(--color-text-secondary); font-size: 13px; }
.tool-result-fields dd { margin: 0; font-size: 13px; line-height: 1.65; overflow-wrap: anywhere; white-space: pre-wrap; }
.tool-snippets { display: grid; gap: 8px; }
.tool-disclosure { min-width: 0; }
.tool-disclosure > summary { display: flex; min-height: 36px; align-items: center; justify-content: space-between; gap: 12px; padding: 8px 0; color: var(--color-text-secondary); font-size: 13px; cursor: pointer; list-style: none; }
.tool-disclosure > summary::-webkit-details-marker, .tool-guide__header::-webkit-details-marker { display: none; }
.tool-disclosure > summary svg, .tool-guide__chevron { flex: 0 0 auto; transition: transform 160ms ease; }
.tool-disclosure[open] > summary svg, .tool-guide[open] > summary .tool-guide__chevron { transform: rotate(180deg); }
.tool-raw-output { margin-top: 12px; border-top: 1px solid var(--color-border-subtle); }
.tool-totp-result { display: grid; gap: 10px; padding: 8px 0; color: var(--color-text-secondary); font-size: 13px; overflow-wrap: anywhere; }
.tool-totp-result__code { color: var(--color-primary); font-size: clamp(32px, 4vw, 42px); font-weight: 650; letter-spacing: .12em; line-height: 1.3; }
.tool-totp-result__progress { display: block; width: 100%; height: 5px; margin: 2px 0 6px; overflow: hidden; border: 0; border-radius: 8px; appearance: none; -webkit-appearance: none; background: var(--color-surface-soft); accent-color: var(--color-primary); }
.tool-totp-result__progress::-webkit-progress-bar { background: var(--color-surface-soft); border-radius: 8px; }
.tool-totp-result__progress::-webkit-progress-value { background: var(--color-primary); border-radius: 8px; }
.tool-totp-result__progress::-moz-progress-bar { background: var(--color-primary); border-radius: 8px; }
.tool-markdown { max-height: 640px; padding: 0 4px; overflow: auto; line-height: 1.75; overflow-wrap: anywhere; }
.tool-markdown :deep(:first-child) { margin-top: 0; }
.tool-markdown :deep(img) { max-width: 100%; height: auto; }
.tool-markdown :deep(pre) { max-width: 100%; padding: 12px; overflow: auto; border-radius: 8px; background: var(--color-surface-soft); font-size: 13px; }
.tool-markdown :deep(table) { display: block; max-width: 100%; overflow-x: auto; border-collapse: collapse; }
.tool-markdown :deep(th), .tool-markdown :deep(td) { padding: 8px; border-bottom: 1px solid var(--color-border); }
.tool-markdown :deep(a) { color: var(--color-primary); text-decoration: underline; }
.tool-error { margin: 0; padding: 12px; border-left: 3px solid var(--color-danger); border-radius: 0 8px 8px 0; background: var(--color-danger-soft); color: var(--color-danger); font-size: 13px; line-height: 1.6; overflow-wrap: anywhere; }
.tool-results { display: grid; max-height: 640px; margin: 0; padding: 0; overflow: auto; list-style: none; }
.tool-results > li { min-width: 0; padding: 14px 0; line-height: 1.6; overflow-wrap: anywhere; }
.tool-results > li + li { border-top: 1px solid var(--color-border-subtle); }
.tool-results strong { display: block; font-size: 14px; }
.tool-results li > span, .tool-results p { color: var(--color-text-secondary); font-size: 13px; }
.tool-results p { margin: 5px 0 0; color: var(--color-text-muted); }
.tool-results--diff li { display: flex; gap: 10px; padding: 8px 10px; font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 13px; white-space: pre-wrap; }
.tool-results--diff li > span { flex: 0 0 12px; color: inherit; }
.tool-results--diff .is-added { color: var(--color-success); background: var(--color-success-soft); }
.tool-results--diff .is-removed { color: var(--color-danger); background: var(--color-danger-soft); }
.tool-qr { display: block; width: 256px; max-width: 100%; height: auto; margin: 12px auto; border-radius: 8px; image-rendering: pixelated; }
.tool-empty { display: grid; min-height: 160px; place-items: center; align-content: center; gap: 8px; padding: 12px; text-align: center; }
.tool-empty__icon { display: grid; width: 36px; height: 36px; margin-bottom: 4px; place-items: center; color: var(--color-text-muted); }
.tool-empty strong { font-size: 14px; font-weight: 550; }
.tool-empty > span:last-child { max-width: 320px; color: var(--color-text-muted); font-size: 13px; line-height: 1.6; }
.tool-guide { margin-top: 16px; padding: 0; }
.tool-guide__header { display: flex; min-height: 64px; align-items: center; gap: 12px; padding: 14px 20px; cursor: pointer; list-style: none; }
.tool-guide__header > div { min-width: 0; flex: 1; }
.tool-guide__header strong { font-size: 14px; font-weight: 550; }
.tool-guide__header p { margin: 4px 0 0; color: var(--color-text-muted); font-size: 12px; line-height: 1.5; }
.tool-guide__icon { display: grid; flex: 0 0 28px; place-items: center; color: var(--color-primary); }
.tool-guide__chevron { color: var(--color-text-muted); }
.tool-guide__content { padding: 4px 20px 20px; }
.tool-guide__steps { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 20px; margin: 0; padding: 16px 0 20px; list-style: none; }
.tool-guide__steps li { display: flex; align-items: start; gap: 10px; }
.tool-guide__steps li > span { display: grid; width: 24px; height: 24px; flex: 0 0 24px; place-items: center; border-radius: 7px; background: var(--color-primary-soft); color: var(--color-primary); font-size: 12px; }
.tool-guide__steps strong { font-size: 14px; font-weight: 550; }
.tool-guide__steps p, .tool-workspace__context-copy p { margin: 5px 0 0; color: var(--color-text-secondary); font-size: 13px; line-height: 1.6; }
.tool-workspace__context-copy { padding-top: 16px; border-top: 1px solid var(--color-border-subtle); }
.tool-workspace__context-copy > strong { font-size: 14px; font-weight: 550; }
.tool-workspace__context-copy ul { display: flex; flex-wrap: wrap; gap: 8px 20px; margin: 12px 0 0; padding: 0; list-style: none; }
.tool-workspace__context-copy li { display: flex; align-items: center; gap: 6px; font-size: 13px; color: var(--color-text-secondary); }
.tool-workspace__context-copy svg { flex: 0 0 auto; color: var(--color-primary); }
.tool-guide__privacy { display: flex; align-items: center; gap: 8px; margin: 16px 0 0; color: var(--color-text-muted); font-size: 12px; line-height: 1.6; }
.tool-guide__privacy svg { flex: 0 0 auto; }
.tool-workspace--diff .tool-workspace__grid { grid-template-columns: minmax(0, 1fr); }
.tool-workspace--diff .tool-form-fields > .tool-field--wide { grid-column: auto; }
@keyframes tool-spin { to { transform: rotate(360deg); } }
@media (max-width: 1100px) {
  .tool-workspace__grid { grid-template-columns: minmax(0, 1fr); }
  .tool-workspace__badges { flex-basis: 100%; }
}
@media (max-width: 600px) {
  .tool-workspace__header { gap: 12px; }
  .tool-workspace__icon { width: 40px; height: 40px; flex-basis: 40px; }
  .tool-workspace__heading { flex-basis: calc(100% - 52px); }
  .tool-workspace h1 { font-size: 22px; }
  .tool-panel { padding: 16px; border-radius: 12px; }
  .tool-form-fields, .tool-form-section__fields, .tool-row,
  .tool-form-section--request .tool-form-section__fields { grid-template-columns: minmax(0, 1fr); }
  .tool-guide { padding: 0; }
  .tool-guide__header { padding: 14px 16px; }
  .tool-guide__content { padding: 0 16px 16px; }
  .tool-guide__steps { grid-template-columns: minmax(0, 1fr); gap: 16px; }
  .tool-result-fields > div { grid-template-columns: minmax(0, 1fr); gap: 6px; }
}
@media (pointer: coarse) {
  .tool-button, .tool-input, .tool-check, .tool-checks label, .tool-disclosure > summary { min-height: 44px; }
  .tool-select :deep(.select-trigger) { min-height: 44px; }
  .tool-input-action { width: 40px; height: 40px; }
}
@media (prefers-reduced-motion: reduce) {
  .tool-input, .tool-button, .tool-disclosure > summary svg, .tool-guide__chevron { transition: none; }
  .tool-spinner { animation: none; }
}
@media (forced-colors: active) {
  .tool-panel, .tool-input, .tool-button, .tool-workspace__badges > span { border: 1px solid CanvasText; }
  .tool-button--primary { background: ButtonFace; color: ButtonText; }
  .tool-input:focus-visible, .tool-input-action:focus-visible, .tool-button:focus-visible,
  .tool-guide__header:focus-visible, .tool-disclosure > summary:focus-visible, .tool-output:focus-visible,
  .tool-markdown:focus-visible, .tool-results:focus-visible { outline-color: Highlight; }
}
</style>
