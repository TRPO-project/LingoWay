export default function ExerciseForm({ exercise, value, onChange, disabled, questionId }) {
  const content = exercise.content || {};
  const format = content.format;

  if (format === 'single_choice') {
    return (
      <div className="testplayer-choices" role="radiogroup" aria-labelledby={questionId}>
        {(content.options || []).map((option) => {
          const selected = value === option.id;
          return (
            <label
              key={option.id}
              className={'testplayer-choice' + (selected ? ' is-selected' : '') + (disabled ? ' is-disabled' : '')}
            >
              <input
                type="radio"
                name={questionId}
                value={option.id}
                checked={selected}
                onChange={() => onChange(option.id)}
                disabled={disabled}
              />
              <span>{option.text}</span>
            </label>
          );
        })}
      </div>
    );
  }

  if (format === 'matching') {
    const selectedPairs = value || {};
    return (
      <div className="testplayer-matching">
        {(content.left_items || []).map((left) => (
          <label key={left.id} className="testplayer-match-row">
            <span className="testplayer-match-word">{left.text}</span>
            <select
              className="testplayer-select"
              value={selectedPairs[left.id] || ''}
              disabled={disabled}
              onChange={(event) => onChange({ ...selectedPairs, [left.id]: event.target.value })}
            >
              <option value="">Выберите пару</option>
              {(content.right_items || []).map((right) => {
                const usedByOther = Object.entries(selectedPairs).some(
                  ([leftId, rightId]) => leftId !== left.id && rightId === right.id,
                );
                return (
                  <option key={right.id} value={right.id} disabled={usedByOther}>
                    {right.text}
                  </option>
                );
              })}
            </select>
          </label>
        ))}
      </div>
    );
  }

  if (format === 'word_order') {
    const sequence = value || [];
    const wordBank = content.word_bank || [];
    return (
      <>
        {content.source_text && content.source_text !== exercise.question_text && (
          <p className="testplayer-source">{content.source_text}</p>
        )}
        <div className="testplayer-sequence" role="group" aria-label="Ваше предложение">
          {sequence.length === 0 && (
            <span className="testplayer-placeholder">Здесь появится ваше предложение</span>
          )}
          {sequence.map((tokenId) => {
            const token = wordBank.find((item) => item.id === tokenId);
            if (!token) return null;
            return (
              <button
                key={tokenId}
                type="button"
                className="testplayer-token testplayer-token--selected"
                aria-label={`Убрать «${token.text}»`}
                onClick={() => onChange(sequence.filter((id) => id !== tokenId))}
                disabled={disabled}
              >
                {token.text}
              </button>
            );
          })}
        </div>
        <div className="testplayer-word-bank" role="group" aria-label="Слова для предложения">
          {wordBank.map((token) => (
            <button
              key={token.id}
              type="button"
              className="testplayer-token"
              onClick={() => onChange([...sequence, token.id])}
              disabled={disabled || sequence.includes(token.id)}
            >
              {token.text}
            </button>
          ))}
        </div>
      </>
    );
  }

  if (format === 'free_text') {
    return (
      <>
        {content.context && <blockquote className="testplayer-context">{content.context}</blockquote>}
        {content.vocabulary?.length > 0 && (
          <p className="testplayer-vocabulary">
            Слова для ответа: {content.vocabulary.join(' · ')}
          </p>
        )}
        <label className="testplayer-text-label">
          <span className="sr-only">Ваш ответ</span>
          <textarea
            className="testplayer-textarea"
            rows={4}
            lang="en"
            value={value || ''}
            maxLength={10000}
            placeholder="Напишите ответ на английском"
            onChange={(event) => onChange(event.target.value)}
            disabled={disabled}
          />
        </label>
      </>
    );
  }

  if (format === 'word_recall') {
    const remembered = value === true;
    const forgotten = value === false;
    return (
      <div className="testplayer-recall">
        <p className="testplayer-recall-hint">
          Ответьте честно: это поможет подобрать слова для повторения.
        </p>
        <div
          className="testplayer-recall-actions"
          role="group"
          aria-label="Удалось ли вспомнить значение слова"
        >
          <button
            type="button"
            className={'testplayer-recall-button' + (remembered ? ' is-selected' : '')}
            aria-pressed={remembered}
            onClick={() => onChange(true)}
            disabled={disabled}
          >
            Помню
          </button>
          <button
            type="button"
            className={'testplayer-recall-button' + (forgotten ? ' is-selected' : '')}
            aria-pressed={forgotten}
            onClick={() => onChange(false)}
            disabled={disabled}
          >
            Не помню
          </button>
        </div>
      </div>
    );
  }

  return <p role="status">Этот формат задания пока недоступен.</p>;
}
