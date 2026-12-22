import React from 'react';
import Icon from './Icon.jsx';
import './landing.css';

const steps = [
  {
    icon: 'file',
    title: 'Добавьте свой текст',
    description: 'Вставьте отрывок на английском или загрузите его в формате TXT, MD или DOCX.',
  },
  {
    icon: 'sliders',
    title: 'Настройте упражнения',
    description: 'Выберите уровень, количество заданий и то, что хотите потренировать.',
  },
  {
    icon: 'book',
    title: 'Пройдите занятие',
    description: 'Подбирайте слова, собирайте предложения и отвечайте на вопросы по прочитанному.',
  },
];

function ExampleNotebook() {
  return (
    <figure className="landing-example" aria-label="Пример задания по тексту">
      <div className="landing-notebook">
        <div className="landing-notebook-rings" aria-hidden="true">
          <i /><i /><i /><i />
        </div>
        <div className="landing-passage">
          <span className="landing-paper-label"><Icon name="book" size={15} /> Отрывок</span>
          <p lang="en">Every Saturday, Nina <mark>borrows</mark> a book from the library.</p>
        </div>
        <div className="landing-question">
          <span className="landing-paper-label"><Icon name="grammar" size={16} /> Пример упражнения</span>
          <p>Вставьте глагол <i lang="en">borrow</i> в нужной форме.</p>
          <div lang="en" className="landing-sentence">Every Saturday, Nina <span className="landing-gap" aria-label="blank">___</span> a book.</div>
        </div>
      </div>
      <span className="landing-pencil" aria-hidden="true" />
    </figure>
  );
}

export default function Landing({ onGenerate }) {
  return (
    <div className="landing">
      <section className="landing-hero" aria-labelledby="landing-title">
        <div className="landing-intro">
          <h1 id="landing-title">Английский <span>по вашим текстам</span></h1>
          <p>Превратите статью, рассказ или свои заметки в упражнения на лексику, грамматику и понимание текста.</p>
          <button className="primary landing-cta" type="button" onClick={onGenerate}>
            Создать упражнения <Icon name="arrow" size={19} />
          </button>
        </div>
        <ExampleNotebook />
      </section>
      <section className="landing-guide" aria-labelledby="landing-guide-title">
        <h2 id="landing-guide-title">Как проходит занятие</h2>
        <ol className="landing-steps">
          {steps.map(({ icon, title, description }) => (
            <li key={icon}>
              <span className="landing-step-icon" aria-hidden="true"><Icon name={icon} size={21} /></span>
              <h3>{title}</h3>
              <p>{description}</p>
            </li>
          ))}
        </ol>
      </section>
    </div>
  );
}
