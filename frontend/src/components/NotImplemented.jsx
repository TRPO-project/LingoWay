export default function NotImplemented({
  title = 'Не реализовано',
  description,
  size = 'md',
  centered = false,
  className = '',
}) {
  const classes = [
    'ui-not-implemented',
    'ui-not-implemented--' + size,
    centered ? 'ui-not-implemented--centered' : '',
    className,
  ].filter(Boolean).join(' ');

  return (
    <div className={classes} role="status">
      <strong className="ui-not-implemented__title">{title}</strong>
      {description && <p className="ui-not-implemented__text">{description}</p>}
    </div>
  );
}
